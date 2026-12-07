package oauth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	githubapi "github.com/google/go-github/v93/github"
	"golang.org/x/oauth2"
)

const ProviderGitHub = "github"

const (
	ErrorOAuthFailed     = "github_oauth_failed"
	ErrorEmailUnverified = "github_email_unverified"
	ErrorProfileInvalid  = "github_profile_invalid"
)

type Error struct {
	Code string
	err  error
}

func (e *Error) Error() string {
	if e.err != nil {
		return e.Code + ": " + e.err.Error()
	}
	return e.Code
}

func (e *Error) Unwrap() error { return e.err }

type Account struct {
	Subject     string
	Login       string
	DisplayName string
	Email       string
}

type Provider interface {
	AuthorizationURL(state string) string
	FetchAccount(ctx context.Context, code string) (Account, error)
}

type GitHubConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	TokenConnect string
	APIConnect   string
	HTTPClient   *http.Client
	AuthorizeURL string
	TokenURL     string
	APIBaseURL   string
}

type GitHub struct {
	oauthConfig oauth2.Config
	httpClient  *http.Client
	apiBaseURL  string
}

func NewGitHub(cfg GitHubConfig) *GitHub {
	client := cfg.HTTPClient
	if client == nil {
		client = newGitHubHTTPClient(strings.TrimSpace(cfg.TokenConnect), strings.TrimSpace(cfg.APIConnect))
	}
	authorizeURL := strings.TrimSpace(cfg.AuthorizeURL)
	if authorizeURL == "" {
		authorizeURL = "https://github.com/login/oauth/authorize"
	}
	tokenURL := strings.TrimSpace(cfg.TokenURL)
	if tokenURL == "" {
		tokenURL = "https://github.com/login/oauth/access_token"
	}
	return &GitHub{
		oauthConfig: oauth2.Config{
			ClientID: strings.TrimSpace(cfg.ClientID), ClientSecret: strings.TrimSpace(cfg.ClientSecret),
			RedirectURL: strings.TrimSpace(cfg.RedirectURL),
			Scopes:      []string{"read:user", "user:email"},
			Endpoint:    oauth2.Endpoint{AuthURL: authorizeURL, TokenURL: tokenURL, AuthStyle: oauth2.AuthStyleInParams},
		},
		httpClient: client, apiBaseURL: strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/"),
	}
}

func newGitHubHTTPClient(tokenConnect, apiConnect string) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if tokenConnect != "" || apiConnect != "" {
		dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			switch {
			case strings.EqualFold(host, "github.com") && tokenConnect != "":
				return dialer.DialContext(ctx, network, tokenConnect)
			case strings.EqualFold(host, "api.github.com") && apiConnect != "":
				return dialer.DialContext(ctx, network, apiConnect)
			default:
				return dialer.DialContext(ctx, network, address)
			}
		}
	}
	return &http.Client{Transport: transport, Timeout: 20 * time.Second}
}

func (g *GitHub) AuthorizationURL(state string) string {
	return g.oauthConfig.AuthCodeURL(state)
}

func (g *GitHub) FetchAccount(ctx context.Context, code string) (Account, error) {
	exchangeContext := context.WithValue(ctx, oauth2.HTTPClient, g.httpClient)
	token, err := g.oauthConfig.Exchange(exchangeContext, strings.TrimSpace(code))
	if err != nil {
		return Account{}, &Error{Code: ErrorOAuthFailed, err: err}
	}
	httpClient := *g.httpClient
	httpClient.Transport = &oauth2.Transport{Base: g.httpClient.Transport, Source: oauth2.StaticTokenSource(token)}
	options := []githubapi.ClientOptionsFunc{
		githubapi.WithHTTPClient(&httpClient),
		githubapi.WithTimeout(15 * time.Second),
	}
	if g.apiBaseURL != "" && g.apiBaseURL != "https://api.github.com" {
		options = append(options, githubapi.WithEnterpriseURLs(g.apiBaseURL, g.apiBaseURL))
	}
	client, err := githubapi.NewClient(options...)
	if err != nil {
		return Account{}, &Error{Code: ErrorOAuthFailed, err: err}
	}
	profile, _, err := client.Users.Get(ctx, "")
	if err != nil {
		return Account{}, &Error{Code: ErrorOAuthFailed, err: err}
	}
	if profile.GetID() <= 0 || strings.TrimSpace(profile.GetLogin()) == "" {
		return Account{}, &Error{Code: ErrorProfileInvalid, err: errors.New("GitHub profile is incomplete")}
	}
	emails, _, err := client.Users.ListEmails(ctx, &githubapi.ListOptions{PerPage: 100})
	if err != nil {
		return Account{}, &Error{Code: ErrorOAuthFailed, err: err}
	}
	email := ""
	for _, item := range emails {
		if !item.GetVerified() || strings.TrimSpace(item.GetEmail()) == "" {
			continue
		}
		if item.GetPrimary() {
			email = item.GetEmail()
			break
		}
		if email == "" {
			email = item.GetEmail()
		}
	}
	if email == "" {
		return Account{}, &Error{Code: ErrorEmailUnverified, err: errors.New("GitHub account has no verified email")}
	}
	return Account{
		Subject: strconv.FormatInt(profile.GetID(), 10), Login: strings.TrimSpace(profile.GetLogin()),
		DisplayName: strings.TrimSpace(profile.GetName()), Email: strings.TrimSpace(email),
	}, nil
}
