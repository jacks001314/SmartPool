package oauth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"google.golang.org/api/idtoken"
)

const ProviderGoogle = "google"

const (
	ErrorGoogleOAuthFailed     = "google_oauth_failed"
	ErrorGoogleEmailUnverified = "google_email_unverified"
	ErrorGoogleProfileInvalid  = "google_profile_invalid"
)

type GoogleIDTokenVerifier func(ctx context.Context, rawToken, audience string) (map[string]any, error)

type GoogleConfig struct {
	ClientID        string
	ClientSecret    string
	RedirectURL     string
	TokenConnect    string
	JWKSConnect     string
	HTTPClient      *http.Client
	AuthorizeURL    string
	TokenURL        string
	ValidateIDToken GoogleIDTokenVerifier
}

type Google struct {
	oauthConfig     oauth2.Config
	httpClient      *http.Client
	validateIDToken GoogleIDTokenVerifier
}

func NewGoogle(cfg GoogleConfig) *Google {
	client := cfg.HTTPClient
	if client == nil {
		client = newGoogleHTTPClient(strings.TrimSpace(cfg.TokenConnect), strings.TrimSpace(cfg.JWKSConnect))
	}
	authorizeURL := strings.TrimSpace(cfg.AuthorizeURL)
	if authorizeURL == "" {
		authorizeURL = "https://accounts.google.com/o/oauth2/v2/auth"
	}
	tokenURL := strings.TrimSpace(cfg.TokenURL)
	if tokenURL == "" {
		tokenURL = "https://oauth2.googleapis.com/token"
	}
	validateIDToken := cfg.ValidateIDToken
	if validateIDToken == nil {
		var validator *idtoken.Validator
		var validatorErr error
		var validatorOnce sync.Once
		validateIDToken = func(ctx context.Context, rawToken, audience string) (map[string]any, error) {
			validatorOnce.Do(func() {
				validator, validatorErr = idtoken.NewValidator(ctx, idtoken.WithHTTPClient(client))
			})
			if validatorErr != nil {
				return nil, validatorErr
			}
			payload, err := validator.Validate(ctx, rawToken, audience)
			if err != nil {
				return nil, err
			}
			return payload.Claims, nil
		}
	}
	return &Google{
		oauthConfig: oauth2.Config{
			ClientID: strings.TrimSpace(cfg.ClientID), ClientSecret: strings.TrimSpace(cfg.ClientSecret),
			RedirectURL: strings.TrimSpace(cfg.RedirectURL),
			Scopes:      []string{"openid", "email", "profile"},
			Endpoint:    oauth2.Endpoint{AuthURL: authorizeURL, TokenURL: tokenURL, AuthStyle: oauth2.AuthStyleInParams},
		},
		httpClient: client, validateIDToken: validateIDToken,
	}
}

func newGoogleHTTPClient(tokenConnect, jwksConnect string) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if tokenConnect != "" || jwksConnect != "" {
		dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			switch {
			case strings.EqualFold(host, "oauth2.googleapis.com") && tokenConnect != "":
				return dialer.DialContext(ctx, network, tokenConnect)
			case strings.EqualFold(host, "www.googleapis.com") && jwksConnect != "":
				return dialer.DialContext(ctx, network, jwksConnect)
			default:
				return dialer.DialContext(ctx, network, address)
			}
		}
	}
	return &http.Client{Transport: transport, Timeout: 20 * time.Second}
}

func (g *Google) AuthorizationURL(state string) string {
	return g.oauthConfig.AuthCodeURL(state)
}

func (g *Google) FetchAccount(ctx context.Context, code string) (Account, error) {
	exchangeContext := context.WithValue(ctx, oauth2.HTTPClient, g.httpClient)
	token, err := g.oauthConfig.Exchange(exchangeContext, strings.TrimSpace(code))
	if err != nil {
		return Account{}, &Error{Code: ErrorGoogleOAuthFailed, err: err}
	}
	rawIDToken, _ := token.Extra("id_token").(string)
	if strings.TrimSpace(rawIDToken) == "" {
		return Account{}, &Error{Code: ErrorGoogleOAuthFailed, err: errors.New("Google token response has no ID token")}
	}
	claims, err := g.validateIDToken(ctx, rawIDToken, g.oauthConfig.ClientID)
	if err != nil {
		return Account{}, &Error{Code: ErrorGoogleOAuthFailed, err: err}
	}
	subject := claimString(claims, "sub")
	email := claimString(claims, "email")
	if subject == "" || email == "" {
		return Account{}, &Error{Code: ErrorGoogleProfileInvalid, err: errors.New("Google profile is incomplete")}
	}
	if !claimBool(claims, "email_verified") {
		return Account{}, &Error{Code: ErrorGoogleEmailUnverified, err: errors.New("Google account email is not verified")}
	}
	displayName := claimString(claims, "name")
	return Account{
		Subject: subject, Login: email, DisplayName: displayName, Email: email,
	}, nil
}

func claimString(claims map[string]any, key string) string {
	value, _ := claims[key].(string)
	return strings.TrimSpace(value)
}

func claimBool(claims map[string]any, key string) bool {
	switch value := claims[key].(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(strings.TrimSpace(value), "true")
	default:
		return false
	}
}
