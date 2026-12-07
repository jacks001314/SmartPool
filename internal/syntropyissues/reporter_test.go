package syntropyissues

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	githubapi "github.com/google/go-github/v93/github"
)

type rewriteTransport struct {
	target *urlTarget
	base   http.RoundTripper
}

type urlTarget struct {
	scheme string
	host   string
}

func (t *rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	copy := request.Clone(request.Context())
	copy.URL.Scheme = t.target.scheme
	copy.URL.Host = t.target.host
	return t.base.RoundTrip(copy)
}

func TestGitHubReporterCreatesSyntropyIssue(t *testing.T) {
	t.Parallel()
	var captured githubapi.CreateIssueRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/repos/Ch3nYe/Syntropy/issues" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("authorization = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"number":42,"html_url":"https://github.com/Ch3nYe/Syntropy/issues/42"}`))
	}))
	defer server.Close()
	serverURL := strings.TrimPrefix(server.URL, "http://")
	httpClient := &http.Client{Transport: &rewriteTransport{
		target: &urlTarget{scheme: "http", host: serverURL},
		base:   http.DefaultTransport,
	}}
	reporter, err := NewGitHubReporter(GitHubConfig{
		Token: "test-token", Repository: "Ch3nYe/Syntropy", HTTPClient: httpClient,
	})
	if err != nil {
		t.Fatal(err)
	}
	created, err := reporter.Create(context.Background(), Report{
		ID: "fb_123", Category: "bug", Message: "Desktop crashes when opening the composer.\nSecond line.",
		PageURL: "/app/overview",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Number != 42 || created.URL != "https://github.com/Ch3nYe/Syntropy/issues/42" {
		t.Fatalf("unexpected created issue %+v", created)
	}
	if !strings.HasPrefix(captured.Title, "[bug] Desktop crashes") {
		t.Fatalf("unexpected title %q", captured.Title)
	}
	if captured.Body == nil || !strings.Contains(*captured.Body, "fb_123") || !strings.Contains(*captured.Body, "/app/overview") {
		t.Fatalf("unexpected body %v", captured.Body)
	}
}

func TestGitHubReporterRejectsIncompleteConfiguration(t *testing.T) {
	t.Parallel()
	if _, err := NewGitHubReporter(GitHubConfig{Repository: "Ch3nYe/Syntropy"}); err == nil {
		t.Fatal("expected missing token to fail")
	}
	if _, err := NewGitHubReporter(GitHubConfig{Token: "token", Repository: "invalid"}); err == nil {
		t.Fatal("expected invalid repository to fail")
	}
}

func TestGitHubReporterSurfacesDeliveryFailure(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"Bad credentials"}`))
	}))
	defer server.Close()
	serverURL := strings.TrimPrefix(server.URL, "http://")
	reporter, err := NewGitHubReporter(GitHubConfig{
		Token: "test-token", Repository: "Ch3nYe/Syntropy",
		HTTPClient: &http.Client{Transport: &rewriteTransport{
			target: &urlTarget{scheme: "http", host: serverURL}, base: http.DefaultTransport,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = reporter.Create(context.Background(), Report{ID: "fb_1", Category: "other", Message: "valid issue text"})
	if err == nil {
		t.Fatal("expected GitHub failure")
	}
	if strings.Contains(err.Error(), "test-token") {
		t.Fatal("delivery error leaked the token")
	}
	if !errors.Is(err, context.Canceled) && !strings.Contains(err.Error(), "401") {
		t.Fatalf("delivery error does not identify status: %v", err)
	}
}
