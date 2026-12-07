package policy

import (
	"strings"
	"testing"
)

func TestNormalizeKnownProvider(t *testing.T) {
	p := URLPolicy{}
	got, err := p.Normalize("openai", "https://api.openai.com/v1/")
	if err != nil || got != "https://api.openai.com/v1" {
		t.Fatalf("got %q err %v", got, err)
	}
	if _, err := p.Normalize("openai", "http://api.openai.com/v1"); err == nil {
		t.Fatal("http must fail in production mode")
	}
}

func TestNormalizeAllowsPublicCompatibleRelay(t *testing.T) {
	p := URLPolicy{}
	got, err := p.Normalize("deepseek", "https://relay.example.com/compatible/v1/")
	if err != nil || got != "https://relay.example.com/compatible/v1" {
		t.Fatalf("got %q err %v", got, err)
	}
}

func TestNormalizeRejectsPrivateAndLocalHosts(t *testing.T) {
	p := URLPolicy{}
	for _, raw := range []string{
		"https://127.0.0.1/v1",
		"https://10.1.2.3/v1",
		"https://172.16.1.2/v1",
		"https://192.168.1.2/v1",
		"https://[::1]/v1",
		"https://localhost/v1",
		"https://service.internal/v1",
		"https://relay.local/v1",
		"https://relay.example.com:8443/v1",
	} {
		if _, err := p.Normalize("openai", raw); err == nil {
			t.Fatalf("expected rejection for %s", raw)
		}
	}
}

func TestNormalizeRejectsMetadata(t *testing.T) {
	p := URLPolicy{AllowPrivate: true}
	for _, raw := range []string{
		"http://169.254.169.254/latest/meta-data",
		"http://[fe80::1]/v1",
		"http://metadata.google.internal/v1",
	} {
		if _, err := p.Normalize("openai", raw); err == nil {
			t.Fatalf("expected rejection for %s", raw)
		}
	}
}

func TestNormalizePrivateMock(t *testing.T) {
	p := URLPolicy{AllowPrivate: true}
	got, err := p.Normalize("custom-relay", "http://mock-provider:8080/v1")
	if err != nil || !strings.HasSuffix(got, "/v1") {
		t.Fatalf("got %q err %v", got, err)
	}
}

func TestNormalizeCustomProviderRequiresBaseURL(t *testing.T) {
	p := URLPolicy{AllowPrivate: true}
	if _, err := p.Normalize("custom", ""); err == nil {
		t.Fatal("custom provider without a Base URL must fail")
	}
	got, err := p.Normalize("custom", "https://relay.example.com/v1")
	if err != nil || got != "https://relay.example.com/v1" {
		t.Fatalf("got %q err %v", got, err)
	}
}

func TestNormalizeAllowsDockerHostGateway(t *testing.T) {
	p := URLPolicy{AllowPrivate: true}
	got, err := p.Normalize("qax", "http://host.docker.internal:40001/v1")
	if err != nil || got != "http://host.docker.internal:40001/v1" {
		t.Fatalf("got %q err %v", got, err)
	}
}
