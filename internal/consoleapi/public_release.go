package consoleapi

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/apperr"
)

const maxDistributionBytes = 256 * 1024

type PublicRelease struct {
	ProductVersion string           `json:"product_version"`
	Channel        string           `json:"channel"`
	PublishedAt    string           `json:"published_at"`
	Downloads      []PublicDownload `json:"downloads"`
}

type PublicDownload struct {
	Platform      string   `json:"platform"`
	Arch          string   `json:"arch"`
	Filename      string   `json:"filename"`
	Size          int64    `json:"size"`
	SHA256        string   `json:"sha256"`
	URL           string   `json:"url"`
	AlternateURLs []string `json:"alternate_urls,omitempty"`
}

type signedDistributionEnvelope struct {
	Payload   json.RawMessage `json:"payload"`
	Signature string          `json:"signature"`
}

type distributionPayload struct {
	Channel        string                  `json:"channel"`
	ProductVersion string                  `json:"productVersion"`
	PublishedAt    string                  `json:"publishedAt"`
	ExpiresAt      string                  `json:"expiresAt"`
	Components     []distributionComponent `json:"components"`
}

type distributionComponent struct {
	Name      string                 `json:"name"`
	Artifacts []distributionArtifact `json:"artifacts"`
}

type distributionArtifact struct {
	OS       string   `json:"os"`
	Arch     string   `json:"arch"`
	Filename string   `json:"filename"`
	SHA256   string   `json:"sha256"`
	Size     int64    `json:"size"`
	Slot     string   `json:"slot"`
	URL      string   `json:"url"`
	URLs     []string `json:"urls,omitempty"`
}

func appendCanonical(dst []byte, value any) ([]byte, error) {
	switch typed := value.(type) {
	case nil:
		return append(dst, "null"...), nil
	case bool:
		return append(dst, fmt.Sprintf("%t", typed)...), nil
	case json.Number:
		return append(dst, typed.String()...), nil
	case float64:
		return append(dst, fmt.Sprintf("%v", typed)...), nil
	case int:
		return append(dst, fmt.Sprintf("%d", typed)...), nil
	case int64:
		return append(dst, fmt.Sprintf("%d", typed)...), nil
	case string:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return nil, err
		}
		return append(dst, encoded...), nil
	case []any:
		dst = append(dst, '[')
		for index, item := range typed {
			if index > 0 {
				dst = append(dst, ',')
			}
			next, err := appendCanonical(dst, item)
			if err != nil {
				return nil, err
			}
			dst = next
		}
		return append(dst, ']'), nil
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		dst = append(dst, '{')
		for index, key := range keys {
			if index > 0 {
				dst = append(dst, ',')
			}
			encodedKey, _ := json.Marshal(key)
			dst = append(dst, encodedKey...)
			dst = append(dst, ':')
			next, err := appendCanonical(dst, typed[key])
			if err != nil {
				return nil, err
			}
			dst = next
		}
		return append(dst, '}'), nil
	default:
		return nil, fmt.Errorf("unsupported JSON value %T", value)
	}
}

func parseDistributionPublicKey(raw string) (ed25519.PublicKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(raw)))
	if block == nil {
		return nil, errors.New("distribution public key is not PEM")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	publicKey, ok := key.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("distribution public key is not Ed25519")
	}
	return publicKey, nil
}

func verifyDistribution(candidate []byte, publicKeyPEM string, now time.Time) (distributionPayload, error) {
	var envelope signedDistributionEnvelope
	if err := json.Unmarshal(candidate, &envelope); err != nil {
		return distributionPayload{}, errors.New("invalid distribution envelope")
	}
	signature, err := base64.StdEncoding.DecodeString(envelope.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return distributionPayload{}, errors.New("invalid distribution signature")
	}
	publicKey, err := parseDistributionPublicKey(publicKeyPEM)
	if err != nil {
		return distributionPayload{}, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(envelope.Payload)))
	decoder.UseNumber()
	var generic any
	if err := decoder.Decode(&generic); err != nil {
		return distributionPayload{}, errors.New("invalid distribution payload")
	}
	canonical, err := appendCanonical(nil, generic)
	if err != nil {
		return distributionPayload{}, err
	}
	if !ed25519.Verify(publicKey, canonical, signature) {
		return distributionPayload{}, errors.New("distribution signature verification failed")
	}
	var payload distributionPayload
	decoder = json.NewDecoder(strings.NewReader(string(envelope.Payload)))
	if err := decoder.Decode(&payload); err != nil {
		return distributionPayload{}, err
	}
	if payload.Channel == "" || payload.ProductVersion == "" {
		return distributionPayload{}, errors.New("distribution payload is incomplete")
	}
	published, err := time.Parse(time.RFC3339, payload.PublishedAt)
	if err != nil || published.After(now.Add(5*time.Minute)) {
		return distributionPayload{}, errors.New("distribution published_at is invalid")
	}
	expires, err := time.Parse(time.RFC3339, payload.ExpiresAt)
	if err != nil || !expires.After(now) {
		return distributionPayload{}, errors.New("distribution feed has expired")
	}
	return payload, nil
}

func publicDownloads(payload distributionPayload) []PublicDownload {
	downloads := make([]PublicDownload, 0)
	seen := map[string]bool{}
	for _, component := range payload.Components {
		if component.Name != "product" {
			continue
		}
		for _, artifact := range component.Artifacts {
			if artifact.Slot != "desktop" || artifact.OS == "" || artifact.Arch == "" {
				continue
			}
			key := artifact.OS + "/" + artifact.Arch
			if seen[key] {
				continue
			}
			seen[key] = true
			downloads = append(downloads, PublicDownload{
				Platform: artifact.OS, Arch: artifact.Arch, Filename: artifact.Filename,
				Size: artifact.Size, SHA256: artifact.SHA256, URL: artifact.URL,
				AlternateURLs: append([]string(nil), artifact.URLs...),
			})
		}
	}
	sort.Slice(downloads, func(i, j int) bool {
		return downloads[i].Platform < downloads[j].Platform || downloads[i].Platform == downloads[j].Platform && downloads[i].Arch < downloads[j].Arch
	})
	return downloads
}

func (s *Server) handlePublicRelease(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(s.cfg.UpdateDistributionURL) == "" || strings.TrimSpace(s.cfg.UpdatePublicKeyPEM) == "" {
		writeError(w, r, apperr.New(http.StatusServiceUnavailable, "release_feed_unavailable", "The release feed is not configured."))
		return
	}
	source, err := url.Parse(s.cfg.UpdateDistributionURL)
	if err != nil {
		writeError(w, r, apperr.New(http.StatusServiceUnavailable, "release_feed_invalid", "The release feed address is invalid."))
		return
	}
	if source.Scheme != "https" {
		writeError(w, r, apperr.New(http.StatusServiceUnavailable, "release_feed_insecure", "The release feed must use HTTPS."))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source.String(), nil)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	request.Header.Set("Accept", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		writeError(w, r, apperr.New(http.StatusBadGateway, "release_feed_unreachable", "The release feed could not be reached."))
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		writeError(w, r, apperr.New(http.StatusBadGateway, "release_feed_failed", "The release feed returned an invalid status."))
		return
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxDistributionBytes+1))
	if err != nil || len(body) > maxDistributionBytes {
		writeError(w, r, apperr.New(http.StatusBadGateway, "release_feed_invalid", "The release feed response is invalid."))
		return
	}
	payload, err := verifyDistribution(body, s.cfg.UpdatePublicKeyPEM, s.now())
	if err != nil {
		writeError(w, r, apperr.New(http.StatusBadGateway, "release_feed_untrusted", "The release feed could not be verified."))
		return
	}
	writeJSON(w, http.StatusOK, PublicRelease{ProductVersion: payload.ProductVersion, Channel: payload.Channel, PublishedAt: payload.PublishedAt, Downloads: publicDownloads(payload)})
}
