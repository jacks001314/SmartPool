package consoleapi

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"testing"
	"time"
)

func testDistributionPublicKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey, string) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	return publicKey, privateKey, string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

func signedDistribution(t *testing.T, privateKey ed25519.PrivateKey, payload map[string]any) []byte {
	t.Helper()
	canonical, err := appendCanonical(nil, payload)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := json.Marshal(map[string]any{
		"payload":   payload,
		"signature": base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, canonical)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return envelope
}

func TestVerifyDistributionAndPublicDownloads(t *testing.T) {
	_, privateKey, publicKeyPEM := testDistributionPublicKey(t)
	now := time.Now().UTC()
	payload := map[string]any{
		"channel":        "stable",
		"product":        "syntropy",
		"productVersion": "0.5.39",
		"publishedAt":    now.Add(-time.Hour).Format(time.RFC3339),
		"expiresAt":      now.Add(time.Hour).Format(time.RFC3339),
		"components": []any{map[string]any{
			"name": "product", "kind": "product", "version": "0.5.39",
			"artifacts": []any{
				map[string]any{"os": "windows", "arch": "amd64", "slot": "desktop", "filename": "SyntropySetup.exe", "sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "size": 42, "url": "https://cdn.example/download/win"},
				map[string]any{"os": "darwin", "arch": "arm64", "slot": "desktop", "filename": "Syntropy.dmg", "sha256": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "size": 43, "url": "https://cdn.example/download/mac"},
				map[string]any{"os": "windows", "arch": "amd64", "slot": "mbot", "filename": "mbot.exe", "sha256": "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", "size": 44, "url": "https://cdn.example/download/mbot"},
			},
		}},
	}
	verified, err := verifyDistribution(signedDistribution(t, privateKey, payload), publicKeyPEM, now)
	if err != nil {
		t.Fatal(err)
	}
	downloads := publicDownloads(verified)
	if len(downloads) != 2 || downloads[0].Platform != "darwin" || downloads[1].Platform != "windows" {
		t.Fatalf("unexpected public downloads: %+v", downloads)
	}
}

func TestVerifyDistributionRejectsInvalidAndExpiredFeeds(t *testing.T) {
	_, privateKey, publicKeyPEM := testDistributionPublicKey(t)
	now := time.Now().UTC()
	base := map[string]any{
		"channel": "stable", "product": "syntropy", "productVersion": "0.5.39",
		"publishedAt": now.Add(-time.Hour).Format(time.RFC3339),
		"expiresAt":   now.Add(time.Hour).Format(time.RFC3339),
		"components":  []any{map[string]any{"name": "product", "version": "0.5.39", "artifacts": []any{}}},
	}
	encoded := signedDistribution(t, privateKey, base)
	var envelope map[string]any
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		t.Fatal(err)
	}
	envelope["signature"] = base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	tampered, _ := json.Marshal(envelope)
	if _, err := verifyDistribution(tampered, publicKeyPEM, now); err == nil {
		t.Fatal("tampered feed accepted")
	}
	base["expiresAt"] = now.Add(-time.Minute).Format(time.RFC3339)
	if _, err := verifyDistribution(signedDistribution(t, privateKey, base), publicKeyPEM, now); err == nil {
		t.Fatal("expired feed accepted")
	}
}
