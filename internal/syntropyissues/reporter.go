package syntropyissues

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	githubapi "github.com/google/go-github/v93/github"
)

const defaultAPIHost = "api.github.com"

// Report is the user-authored issue context sent to the Syntropy repository.
// It intentionally excludes account email and tenant data so a public issue
// cannot expose control-plane identities.
type Report struct {
	ID       string
	Category string
	Message  string
	PageURL  string
}

type CreatedIssue struct {
	Number int
	URL    string
}

type Reporter interface {
	Create(context.Context, Report) (CreatedIssue, error)
}

type GitHubConfig struct {
	Token      string
	Repository string
	APIConnect string
	HTTPClient *http.Client
}

type GitHubReporter struct {
	client *githubapi.Client
	owner  string
	repo   string
}

func NewGitHubReporter(cfg GitHubConfig) (*GitHubReporter, error) {
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		return nil, errors.New("Syntropy issue token is required")
	}
	owner, repo, err := splitRepository(cfg.Repository)
	if err != nil {
		return nil, err
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = newAPIClient(strings.TrimSpace(cfg.APIConnect))
	}
	client, err := githubapi.NewClient(
		githubapi.WithHTTPClient(httpClient),
		githubapi.WithAuthToken(token),
		githubapi.WithTimeout(20*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("create GitHub issue client: %w", err)
	}
	return &GitHubReporter{client: client, owner: owner, repo: repo}, nil
}

func splitRepository(raw string) (string, string, error) {
	value := strings.TrimSpace(raw)
	owner, repo, ok := strings.Cut(value, "/")
	if !ok || owner == "" || repo == "" || strings.Contains(repo, "/") {
		return "", "", errors.New("Syntropy issue repository must be owner/name")
	}
	if !validRepositoryPart(owner) || !validRepositoryPart(repo) {
		return "", "", errors.New("Syntropy issue repository contains invalid characters")
	}
	return owner, repo, nil
}

func validRepositoryPart(value string) bool {
	if len(value) > 100 {
		return false
	}
	for _, character := range value {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || character == '-' || character == '_' || character == '.' {
			continue
		}
		return false
	}
	return true
}

func newAPIClient(apiConnect string) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if apiConnect != "" {
		dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			if strings.EqualFold(host, defaultAPIHost) {
				return dialer.DialContext(ctx, network, apiConnect)
			}
			return dialer.DialContext(ctx, network, address)
		}
	}
	return &http.Client{Transport: transport, Timeout: 20 * time.Second}
}

func (r *GitHubReporter) Create(ctx context.Context, report Report) (CreatedIssue, error) {
	title := issueTitle(report)
	body := issueBody(report)
	issue, _, err := r.client.Issues.Create(ctx, r.owner, r.repo, githubapi.CreateIssueRequest{
		Title: title,
		Body:  &body,
	})
	if err != nil {
		return CreatedIssue{}, fmt.Errorf("create Syntropy GitHub issue: %w", err)
	}
	if issue == nil || issue.GetNumber() <= 0 || strings.TrimSpace(issue.GetHTMLURL()) == "" {
		return CreatedIssue{}, errors.New("GitHub returned an incomplete issue")
	}
	return CreatedIssue{Number: issue.GetNumber(), URL: issue.GetHTMLURL()}, nil
}

func issueTitle(report Report) string {
	summary := ""
	for _, line := range strings.Split(report.Message, "\n") {
		summary = strings.TrimSpace(line)
		if summary != "" {
			break
		}
	}
	summary = strings.Join(strings.Fields(summary), " ")
	summary = truncateRunes(summary, 110)
	return fmt.Sprintf("%s %s", categoryPrefix(report.Category), summary)
}

func categoryPrefix(category string) string {
	switch strings.TrimSpace(strings.ToLower(category)) {
	case "bug":
		return "[bug]"
	case "feature":
		return "[feature]"
	case "experience":
		return "[opti]"
	default:
		return "[feedback]"
	}
}

func issueBody(report Report) string {
	source := "`" + strings.TrimSpace(report.PageURL) + "`"
	if strings.TrimSpace(report.PageURL) == "" {
		source = "Not provided"
	}
	return fmt.Sprintf(`## Syntropy issue

**Report ID:** `+"`%s`"+`
**Category:** %s
**Console page:** %s

### Description

%s

---

This report was submitted through the Syntropy Model Gateway console. Reply in this issue for follow-up; no account email is attached.
`, truncateRunes(strings.TrimSpace(report.ID), 80), categoryLabel(report.Category), source,
		strings.TrimSpace(report.Message))
}

func categoryLabel(category string) string {
	switch strings.TrimSpace(strings.ToLower(category)) {
	case "bug":
		return "Bug"
	case "feature":
		return "Feature request"
	case "experience":
		return "Experience improvement"
	default:
		return "Other"
	}
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit-1]) + "…"
}
