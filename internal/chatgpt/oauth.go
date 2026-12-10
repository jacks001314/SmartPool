package chatgpt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	AuthorizationEndpoint  = "https://auth.openai.com/oauth/authorize"
	TokenEndpoint          = "https://auth.openai.com/oauth/token"
	DefaultClientID        = "app_EMoamEEZ73f0CkXaXp7hrann"
	DefaultRedirectURI     = "http://localhost:1455/auth/callback"
	DefaultScope           = "openid email profile offline_access"
	RefreshReasonProactive = "proactive_expiry"
	RefreshReasonRecovery  = "unauthorized_recovery"
)

var ErrInvalidGrant = errors.New("chatgpt refresh token was rejected")

type OAuthConfig struct {
	ClientID          string
	RedirectURI       string
	Scope             string
	Authorize         string
	Token             string
	HTTPClient        *http.Client
	DeviceCode        string
	DeviceToken       string
	DeviceVerify      string
	DeviceRedirectURI string
}

var refreshGroup singleflight.Group

func DefaultOAuthConfig() OAuthConfig {
	return OAuthConfig{
		ClientID: DefaultClientID, RedirectURI: DefaultRedirectURI, Scope: DefaultScope,
		Authorize: AuthorizationEndpoint, Token: TokenEndpoint,
		HTTPClient: &http.Client{Timeout: 20 * time.Second},
		DeviceCode: DeviceCodeEndpoint, DeviceToken: DeviceTokenEndpoint,
		DeviceVerify: DeviceVerifyURL, DeviceRedirectURI: deviceRedirectURI,
	}
}

func (c OAuthConfig) normalized() OAuthConfig {
	if c.ClientID == "" {
		c.ClientID = DefaultClientID
	}
	if c.RedirectURI == "" {
		c.RedirectURI = DefaultRedirectURI
	}
	if c.Scope == "" {
		c.Scope = DefaultScope
	}
	if c.Authorize == "" {
		c.Authorize = AuthorizationEndpoint
	}
	if c.Token == "" {
		c.Token = TokenEndpoint
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 20 * time.Second}
	}
	if c.DeviceCode == "" {
		c.DeviceCode = DeviceCodeEndpoint
	}
	if c.DeviceToken == "" {
		c.DeviceToken = DeviceTokenEndpoint
	}
	if c.DeviceVerify == "" {
		c.DeviceVerify = DeviceVerifyURL
	}
	if c.DeviceRedirectURI == "" {
		c.DeviceRedirectURI = deviceRedirectURI
	}
	return c
}

func AuthorizationURL(config OAuthConfig, state, challenge string) string {
	config = config.normalized()
	values := url.Values{}
	values.Set("client_id", config.ClientID)
	values.Set("response_type", "code")
	values.Set("redirect_uri", config.RedirectURI)
	values.Set("scope", config.Scope)
	values.Set("state", state)
	values.Set("code_challenge", challenge)
	values.Set("code_challenge_method", "S256")
	values.Set("prompt", "login")
	values.Set("id_token_add_organizations", "true")
	values.Set("codex_cli_simplified_flow", "true")
	return config.Authorize + "?" + values.Encode()
}

func NewPKCE() (verifier, challenge string, err error) {
	random := make([]byte, 96)
	if _, err := randRead(random); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(random)
	digest := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(digest[:])
	return verifier, challenge, nil
}

func ExchangeCode(ctx context.Context, config OAuthConfig, code, verifier string) (Credentials, error) {
	config = config.normalized()
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", config.ClientID)
	form.Set("code", strings.TrimSpace(code))
	form.Set("redirect_uri", config.RedirectURI)
	form.Set("code_verifier", verifier)
	return tokenRequestForm(ctx, config, form)
}

func Refresh(ctx context.Context, config OAuthConfig, current Credentials) (Credentials, error) {
	return RefreshWithReason(ctx, config, current, RefreshReasonProactive)
}

func RefreshAfterUnauthorized(ctx context.Context, config OAuthConfig, current Credentials) (Credentials, error) {
	return RefreshWithReason(ctx, config, current, RefreshReasonRecovery)
}

func RefreshWithReason(ctx context.Context, config OAuthConfig, current Credentials, reason string) (Credentials, error) {
	config = config.normalized()
	if strings.TrimSpace(current.RefreshToken) == "" {
		return Credentials{}, ErrInvalidGrant
	}
	if reason == "" {
		reason = RefreshReasonProactive
	}
	keyMaterial := config.Token + "\x00" + config.ClientID + "\x00" + current.RefreshToken
	digest := sha256.Sum256([]byte(keyMaterial))
	key := fmt.Sprintf("%x", digest[:])
	value, err, _ := refreshGroup.Do(key, func() (any, error) {
		refreshContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
		defer cancel()
		return refreshOnce(refreshContext, config, current, reason)
	})
	if err != nil {
		return Credentials{}, err
	}
	refreshed := value.(Credentials)
	if refreshed.RefreshToken == "" {
		refreshed.RefreshToken = current.RefreshToken
	}
	if refreshed.IDToken == "" {
		refreshed.IDToken = current.IDToken
	}
	if refreshed.AccountID == "" {
		refreshed.AccountID = current.AccountID
	}
	if refreshed.Email == "" {
		refreshed.Email = current.Email
	}
	if refreshed.Plan == "" {
		refreshed.Plan = current.Plan
	}
	return refreshed, nil
}

func refreshOnce(ctx context.Context, config OAuthConfig, current Credentials, reason string) (Credentials, error) {
	payload := map[string]string{
		"client_id":      config.ClientID,
		"grant_type":     "refresh_token",
		"refresh_token":  current.RefreshToken,
		"refresh_reason": reason,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Credentials{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, config.Token, bytes.NewReader(body))
	if err != nil {
		return Credentials{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	return doTokenRequest(request, config.HTTPClient)
}

func tokenRequestForm(ctx context.Context, config OAuthConfig, form url.Values) (Credentials, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, config.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return Credentials{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	return doTokenRequest(request, config.HTTPClient)
}

func doTokenRequest(request *http.Request, client *http.Client) (Credentials, error) {
	response, err := client.Do(request)
	if err != nil {
		return Credentials{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		var body map[string]any
		_ = json.NewDecoder(response.Body).Decode(&body)
		code := tokenErrorCode(body)
		if code == "invalid_grant" || code == "invalid_refresh_token" || code == "refresh_token_reused" {
			return Credentials{}, ErrInvalidGrant
		}
		return Credentials{}, fmt.Errorf("chatgpt token endpoint returned %d: %s", response.StatusCode, code)
	}
	var payload struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		IDToken      string `json:"id_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return Credentials{}, err
	}
	if strings.TrimSpace(payload.AccessToken) == "" {
		return Credentials{}, errors.New("chatgpt token response has no access token")
	}
	now := time.Now().UTC()
	expiresAt := now.Add(time.Hour)
	if payload.ExpiresIn > 0 {
		expiresAt = now.Add(time.Duration(payload.ExpiresIn) * time.Second)
	} else {
		expiresAt = ExpiresFromJWT(payload.AccessToken, expiresAt)
	}
	identity, _ := IdentityFromIDToken(payload.IDToken)
	if identity.AccountID == "" || identity.Plan == "" {
		if fromAccess, err := IdentityFromAccessToken(payload.AccessToken); err == nil {
			if identity.AccountID == "" {
				identity.AccountID = fromAccess.AccountID
			}
			if identity.Plan == "" {
				identity.Plan = fromAccess.Plan
			}
			if identity.Email == "" {
				identity.Email = fromAccess.Email
			}
		}
	}
	return Credentials{
		AccessToken: payload.AccessToken, RefreshToken: payload.RefreshToken,
		IDToken: payload.IDToken, AccountID: identity.AccountID, Email: identity.Email,
		Plan: identity.Plan, ExpiresAt: expiresAt,
	}, nil
}

func tokenErrorCode(body map[string]any) string {
	code := claimString(body, "error")
	if code != "" {
		return code
	}
	if nested, ok := body["error"].(map[string]any); ok {
		code = claimString(nested, "code")
		if code != "" {
			return code
		}
	}
	return claimString(body, "code")
}
