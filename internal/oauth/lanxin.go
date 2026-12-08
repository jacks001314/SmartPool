package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const ProviderLanxin = "lanxin"

const (
	ErrorLanxinOAuthFailed    = "lanxin_oauth_failed"
	ErrorLanxinProfileInvalid = "lanxin_profile_invalid"
)

// LanxinConfig describes the Lanxin open-platform credentials and endpoints.
// For the public cloud deployment the authorization server is
// https://passport.lanxin.cn and the API gateway is
// https://open.e.lanxin.cn/open/apigw. Private deployments normally use
// different hostnames for both values.
type LanxinConfig struct {
	AppID          string
	AppSecret      string
	RedirectURL    string
	AuthorizeURL   string
	APIBaseURL     string
	HTTPClient     *http.Client
	AuthorizeScope string
}

type Lanxin struct {
	appID        string
	appSecret    string
	redirectURL  string
	authorizeURL string
	apiBaseURL   string
	scope        string
	httpClient   *http.Client

	tokenMu      sync.Mutex
	appToken     string
	tokenExpires time.Time
}

type lanxinEnvelope struct {
	ErrCode int             `json:"errCode"`
	ErrMsg  string          `json:"errMsg"`
	Data    json.RawMessage `json:"data"`
}

func NewLanxin(cfg LanxinConfig) *Lanxin {
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	authorizeURL := strings.TrimSpace(cfg.AuthorizeURL)
	apiBaseURL := strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/")
	scope := strings.TrimSpace(cfg.AuthorizeScope)
	if scope == "" {
		scope = "basic_userinfor"
	}
	return &Lanxin{
		appID: strings.TrimSpace(cfg.AppID), appSecret: strings.TrimSpace(cfg.AppSecret),
		redirectURL: strings.TrimSpace(cfg.RedirectURL), authorizeURL: authorizeURL,
		apiBaseURL: apiBaseURL, scope: scope, httpClient: client,
	}
}

func (l *Lanxin) AuthorizationURL(state string) string {
	values := url.Values{}
	values.Set("appid", l.appID)
	values.Set("response_type", "code")
	values.Set("scope", l.scope)
	values.Set("state", state)
	values.Set("redirect_uri", l.redirectURL)
	separator := "?"
	if strings.Contains(l.authorizeURL, "?") {
		separator = "&"
	}
	return l.authorizeURL + separator + values.Encode()
}

func (l *Lanxin) FetchAccount(ctx context.Context, code string) (Account, error) {
	token, err := l.appTokenValue(ctx, false)
	if err != nil {
		return Account{}, &Error{Code: ErrorLanxinOAuthFailed, err: err}
	}
	var exchange struct {
		UserToken string `json:"userToken"`
		StaffID   string `json:"staffId"`
	}
	if err := l.callAuthorized(ctx, token, "/v1/usertoken/create", url.Values{
		"grant_type": {"authorization_code"}, "code": {strings.TrimSpace(code)},
		"redirect_uri": {l.redirectURL},
	}, &exchange); err != nil {
		return Account{}, &Error{Code: ErrorLanxinOAuthFailed, err: err}
	}
	if exchange.UserToken == "" {
		return Account{}, &Error{Code: ErrorLanxinOAuthFailed, err: errors.New("Lanxin token response has no user token")}
	}
	var profile struct {
		StaffID   string `json:"staffId"`
		Name      string `json:"name"`
		Email     string `json:"email"`
		LoginName string `json:"loginName"`
		Mobile    struct {
			Number string `json:"number"`
		} `json:"mobilePhone"`
	}
	if err := l.callAuthorized(ctx, token, "/v1/users/fetch", url.Values{"user_token": {exchange.UserToken}}, &profile); err != nil {
		return Account{}, &Error{Code: ErrorLanxinOAuthFailed, err: err}
	}
	subject := strings.TrimSpace(profile.StaffID)
	if subject == "" {
		subject = strings.TrimSpace(exchange.StaffID)
	}
	if subject == "" {
		return Account{}, &Error{Code: ErrorLanxinProfileInvalid, err: errors.New("Lanxin profile has no staff id")}
	}
	email := strings.TrimSpace(profile.Email)
	if email == "" {
		email = fallbackLanxinEmail(subject)
	}
	return Account{
		Subject: subject, Login: strings.TrimSpace(profile.LoginName),
		DisplayName: strings.TrimSpace(profile.Name), Email: email,
	}, nil
}

func fallbackLanxinEmail(subject string) string {
	sum := sha256.Sum256([]byte(subject))
	return "lanxin-" + hex.EncodeToString(sum[:16]) + "@lanxin.invalid"
}

func (l *Lanxin) appTokenValue(ctx context.Context, force bool) (string, error) {
	l.tokenMu.Lock()
	defer l.tokenMu.Unlock()
	if !force && l.appToken != "" && time.Now().Before(l.tokenExpires) {
		return l.appToken, nil
	}
	requestURL := l.apiBaseURL + "/v1/apptoken/create?" + url.Values{
		"grant_type": {"client_credential"}, "appid": {l.appID}, "secret": {l.appSecret},
	}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return "", err
	}
	body, err := l.doEnvelope(req)
	if err != nil {
		return "", err
	}
	var data struct {
		AppToken  string `json:"appToken"`
		ExpiresIn int    `json:"expiresIn"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return "", fmt.Errorf("lanxin: decode app token: %w", err)
	}
	if data.AppToken == "" {
		return "", errors.New("lanxin: empty app token")
	}
	ttl := time.Duration(data.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	refreshBefore := 5 * time.Minute
	if ttl <= refreshBefore*2 {
		refreshBefore = ttl / 4
	}
	l.appToken = data.AppToken
	l.tokenExpires = time.Now().Add(ttl - refreshBefore)
	return l.appToken, nil
}

func (l *Lanxin) callAuthorized(ctx context.Context, appToken, path string, query url.Values, out any) error {
	values := url.Values{}
	for key, items := range query {
		for _, item := range items {
			values.Add(key, item)
		}
	}
	values.Set("app_token", appToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.apiBaseURL+path+"?"+values.Encode(), nil)
	if err != nil {
		return err
	}
	body, err := l.doEnvelope(req)
	if err != nil {
		return err
	}
	if out != nil && len(body) > 0 {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("lanxin: %s: decode data: %w", path, err)
		}
	}
	return nil
}

func (l *Lanxin) doEnvelope(req *http.Request) (json.RawMessage, error) {
	resp, err := l.httpClient.Do(req)
	if err != nil {
		// url.Error includes the full request URL. The app-token endpoint carries
		// the App Secret in its query string, so only retain the request path and
		// the underlying transport error.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return nil, fmt.Errorf("lanxin: %s: %s", req.URL.Path, urlErr.Err)
		}
		return nil, fmt.Errorf("lanxin: %s: request failed", req.URL.Path)
	}
	defer resp.Body.Close()
	var envelope lanxinEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return nil, fmt.Errorf("lanxin: %s: decode response (http %d): %w", req.URL.Path, resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusOK || envelope.ErrCode != 0 {
		return nil, fmt.Errorf("lanxin: %s: http %d errCode=%d errMsg=%q", req.URL.Path, resp.StatusCode, envelope.ErrCode, envelope.ErrMsg)
	}
	return envelope.Data, nil
}
