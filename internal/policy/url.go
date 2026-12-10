package policy

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

var ErrUnsafeURL = errors.New("provider base URL is not allowed")

type URLPolicy struct {
	AllowPrivate bool
}

var canonicalProviderURLs = map[string]string{
	"openai":   "https://api.openai.com/v1",
	"deepseek": "https://api.deepseek.com/v1",
	"chatgpt":  "https://chatgpt.com/backend-api",
}

const chatGPTBackendPath = "/backend-api"

func (p URLPolicy) Normalize(provider, raw string) (string, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	raw = strings.TrimSpace(raw)
	if raw == "" {
		canonical, known := canonicalProviderURLs[provider]
		if !known {
			return "", fmt.Errorf("%w: custom providers require an explicit Base URL", ErrUnsafeURL)
		}
		raw = canonical
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("%w: malformed URL", ErrUnsafeURL)
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Opaque != "" {
		return "", fmt.Errorf("%w: URL must not contain credentials, query or fragment", ErrUnsafeURL)
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", fmt.Errorf("%w: missing host", ErrUnsafeURL)
	}
	if isMetadataHost(host) {
		return "", fmt.Errorf("%w: metadata endpoints are blocked", ErrUnsafeURL)
	}
	if p.AllowPrivate {
		if parsed.Scheme != "https" && parsed.Scheme != "http" {
			return "", fmt.Errorf("%w: unsupported scheme", ErrUnsafeURL)
		}
	} else {
		if parsed.Scheme != "https" {
			return "", fmt.Errorf("%w: HTTPS is required", ErrUnsafeURL)
		}
		if parsed.Port() != "" && parsed.Port() != "443" {
			return "", fmt.Errorf("%w: non-443 port is not allowed", ErrUnsafeURL)
		}
		if !isPublicHost(host) {
			return "", fmt.Errorf("%w: private and local hosts are not allowed", ErrUnsafeURL)
		}
	}
	path := strings.TrimRight(parsed.EscapedPath(), "/")
	if path == "" {
		path = "/v1"
	}
	if !p.AllowPrivate && provider == "chatgpt" {
		if path != chatGPTBackendPath {
			return "", fmt.Errorf("%w: ChatGPT Base URL must end with /backend-api", ErrUnsafeURL)
		}
	} else if !p.AllowPrivate && !strings.HasSuffix(path, "/v1") {
		return "", fmt.Errorf("%w: provider URL path must end with /v1", ErrUnsafeURL)
	}
	if strings.Contains(path, "..") || strings.Contains(path, "\\") {
		return "", fmt.Errorf("%w: invalid path", ErrUnsafeURL)
	}
	parsed.Path = path
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.User = nil
	return strings.TrimRight(parsed.String(), "/"), nil
}

func isMetadataHost(host string) bool {
	if strings.EqualFold(host, "metadata.google.internal") || strings.EqualFold(host, "metadata") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	return ip.Equal(net.ParseIP("169.254.169.254"))
}

func isPublicHost(host string) bool {
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast()
	}
	return strings.Contains(host, ".")
}
