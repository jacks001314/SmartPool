package desktauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/syntropy/model-gateway/internal/accesskeys"
	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/ids"
	"github.com/syntropy/model-gateway/internal/modelcatalog"
	"github.com/syntropy/model-gateway/internal/secure"
	"github.com/syntropy/model-gateway/internal/store"
)

const (
	ClientID    = "syntropy-desktop"
	Scope       = "models:read responses:write"
	authCodeTTL = time.Minute
)

var (
	base64URLPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43,128}$`)
	statePattern     = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,256}$`)
)

type Config struct {
	ConsoleOrigin    string
	GatewayBaseURL   string
	AuthorizationTTL time.Duration
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
}

type Service struct {
	store      store.Store
	keys       *accesskeys.Service
	hmacSecret []byte
	cfg        Config
	now        func() time.Time
}

type StartInput struct {
	ClientID            string   `json:"client_id"`
	ClientVersion       string   `json:"client_version"`
	DeviceName          string   `json:"device_name"`
	RedirectURI         string   `json:"redirect_uri"`
	CodeChallenge       string   `json:"code_challenge"`
	CodeChallengeMethod string   `json:"code_challenge_method"`
	State               string   `json:"state"`
	RequestedScopes     []string `json:"requested_scopes"`
}

type StartResult struct {
	AuthorizationID string `json:"authorization_id"`
	AuthorizeURL    string `json:"authorize_url"`
	ExpiresIn       int    `json:"expires_in"`
}

type AuthorizationInfo struct {
	ID            string    `json:"id"`
	ClientID      string    `json:"client_id"`
	DeviceName    string    `json:"device_name"`
	ClientVersion string    `json:"client_version"`
	Scope         string    `json:"scope"`
	Models        []string  `json:"models"`
	ExpiresAt     time.Time `json:"expires_at"`
	Status        string    `json:"status"`
}

type ApproveResult struct {
	RedirectURL string `json:"redirect_url"`
	ExpiresIn   int    `json:"expires_in"`
}

type ExchangeInput struct {
	Code         string `json:"code"`
	CodeVerifier string `json:"code_verifier"`
	RedirectURI  string `json:"redirect_uri"`
}

type TokenSet struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int       `json:"expires_in"`
	Scope        string    `json:"scope"`
	GrantID      string    `json:"grant_id"`
	ExpiresAt    time.Time `json:"expires_at"`
	Gateway      Gateway   `json:"gateway"`
	Account      Account   `json:"account"`
}

type Gateway struct {
	BaseURL string `json:"base_url"`
	WireAPI string `json:"wire_api"`
}

type Account struct {
	UserID   string `json:"user_id"`
	Email    string `json:"email"`
	TenantID string `json:"tenant_id"`
}

type GrantView struct {
	ID         string     `json:"id"`
	DeviceName string     `json:"device_name"`
	ClientID   string     `json:"client_id"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	ExpiresAt  time.Time  `json:"expires_at"`
}

func New(st store.Store, keys *accesskeys.Service, hmacSecret []byte, cfg Config) (*Service, error) {
	cfg.ConsoleOrigin = strings.TrimRight(strings.TrimSpace(cfg.ConsoleOrigin), "/")
	cfg.GatewayBaseURL = strings.TrimRight(strings.TrimSpace(cfg.GatewayBaseURL), "/")
	origin, err := url.Parse(cfg.ConsoleOrigin)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" {
		return nil, errors.New("desktop authorization console origin is invalid")
	}
	if !strings.HasPrefix(cfg.GatewayBaseURL, "http://") && !strings.HasPrefix(cfg.GatewayBaseURL, "https://") {
		return nil, errors.New("desktop authorization gateway URL is invalid")
	}
	if cfg.AuthorizationTTL <= 0 {
		cfg.AuthorizationTTL = 10 * time.Minute
	}
	if cfg.AccessTokenTTL <= 0 {
		cfg.AccessTokenTTL = 15 * time.Minute
	}
	if cfg.RefreshTokenTTL <= 0 {
		cfg.RefreshTokenTTL = 365 * 24 * time.Hour
	}
	return &Service{
		store: st, keys: keys, hmacSecret: append([]byte(nil), hmacSecret...), cfg: cfg,
		now: func() time.Time { return time.Now().UTC() },
	}, nil
}

func (s *Service) Start(ctx context.Context, input StartInput) (*StartResult, error) {
	if strings.TrimSpace(input.ClientID) != ClientID {
		return nil, apperr.WithParam(400, "invalid_client", "This desktop client is not authorized.", "client_id")
	}
	if err := validateRedirectURI(input.RedirectURI); err != nil {
		return nil, apperr.WithParam(400, "invalid_redirect_uri", "Use a loopback callback with an explicit port.", "redirect_uri")
	}
	if !statePattern.MatchString(input.State) {
		return nil, apperr.WithParam(400, "invalid_state", "The authorization state is invalid.", "state")
	}
	if input.CodeChallengeMethod != "S256" || !base64URLPattern.MatchString(input.CodeChallenge) {
		return nil, apperr.WithParam(400, "invalid_code_challenge", "Use an S256 PKCE challenge.", "code_challenge")
	}
	deviceName := truncateRunes(strings.TrimSpace(input.DeviceName), 200)
	if deviceName == "" || strings.ContainsAny(deviceName, "\r\n\x00") {
		return nil, apperr.WithParam(400, "invalid_device_name", "The device name is invalid.", "device_name")
	}
	now := s.now()
	item := &store.DeviceAuthorization{
		ID: ids.New("daz_"), ClientID: ClientID, ClientVersion: truncateRunes(strings.TrimSpace(input.ClientVersion), 64),
		DeviceName: deviceName, RedirectURI: strings.TrimRight(input.RedirectURI, "/"), State: input.State,
		CodeChallenge: input.CodeChallenge, CodeChallengeMethod: "S256", Scope: Scope,
		Status: store.DeviceAuthorizationPending, ExpiresAt: now.Add(s.cfg.AuthorizationTTL),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreateDeviceAuthorization(ctx, item); err != nil {
		return nil, apperr.ErrInternal
	}
	return &StartResult{
		AuthorizationID: item.ID,
		AuthorizeURL:    s.cfg.ConsoleOrigin + "/authorize?authorization_id=" + url.QueryEscape(item.ID),
		ExpiresIn:       int(s.cfg.AuthorizationTTL.Seconds()),
	}, nil
}

func (s *Service) Info(ctx context.Context, id string) (*AuthorizationInfo, error) {
	item, err := s.pendingAuthorization(ctx, id)
	if err != nil {
		return nil, err
	}
	models, err := s.platformModels(ctx)
	if err != nil {
		return nil, err
	}
	return &AuthorizationInfo{
		ID: item.ID, ClientID: item.ClientID, DeviceName: item.DeviceName, ClientVersion: item.ClientVersion,
		Scope: item.Scope, Models: models, ExpiresAt: item.ExpiresAt, Status: item.Status,
	}, nil
}

func (s *Service) Approve(ctx context.Context, id, userID, tenantID string) (*ApproveResult, error) {
	item, err := s.pendingAuthorization(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.ensureActive(ctx, userID, tenantID); err != nil {
		return nil, err
	}
	models, err := s.platformModels(ctx)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, apperr.New(409, "platform_model_unavailable", "The platform has no available model for this account.")
	}
	rawCode, err := secure.RandomURLToken(32)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	code := item.ID + "." + rawCode
	now := s.now()
	if err := s.store.ApproveDeviceAuthorization(
		ctx, item.ID, userID, tenantID, s.hash("device-code", code), now.Add(authCodeTTL), now,
	); err != nil {
		return nil, apperr.New(409, "authorization_unavailable", "This authorization request is no longer available.")
	}
	redirect, _ := url.Parse(item.RedirectURI)
	query := redirect.Query()
	query.Set("code", code)
	query.Set("state", item.State)
	redirect.RawQuery = query.Encode()
	return &ApproveResult{RedirectURL: redirect.String(), ExpiresIn: int(authCodeTTL.Seconds())}, nil
}

func (s *Service) Deny(ctx context.Context, id string) error {
	if err := s.store.DenyDeviceAuthorization(ctx, id, store.DeviceAuthorizationDenied, s.now()); err != nil {
		return apperr.ErrNotFound
	}
	return nil
}

func (s *Service) Exchange(ctx context.Context, input ExchangeInput) (*TokenSet, error) {
	if !base64URLPattern.MatchString(input.CodeVerifier) {
		return nil, invalidGrant()
	}
	attemptID, _, ok := strings.Cut(strings.TrimSpace(input.Code), ".")
	if !ok || attemptID == "" {
		return nil, invalidGrant()
	}
	item, err := s.store.GetDeviceAuthorization(ctx, attemptID)
	if err != nil || item.Status != store.DeviceAuthorizationApproved ||
		strings.TrimRight(input.RedirectURI, "/") != item.RedirectURI {
		return nil, invalidGrant()
	}
	challenge := sha256.Sum256([]byte(input.CodeVerifier))
	if !secure.Equal([]byte(base64.RawURLEncoding.EncodeToString(challenge[:])), []byte(item.CodeChallenge)) {
		return nil, invalidGrant()
	}
	now := s.now()
	consumed, err := s.store.ConsumeDeviceAuthorization(ctx, attemptID, s.hash("device-code", input.Code), now)
	if err != nil {
		return nil, apperr.New(400, "invalid_grant", "The authorization code is expired or already used.")
	}
	if err := s.ensureActive(ctx, consumed.UserID, consumed.TenantID); err != nil {
		return nil, err
	}
	return s.issue(ctx, consumed, now)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (*TokenSet, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if !strings.HasPrefix(refreshToken, "srt_") {
		return nil, invalidGrant()
	}
	oldHash := s.hash("refresh", refreshToken)
	grant, err := s.store.GetDesktopGrantByRefreshHash(ctx, oldHash)
	if err != nil || grant.RevokedAt != nil || !grant.RefreshExpiresAt.After(s.now()) {
		return nil, apperr.New(400, "invalid_grant", "The refresh token is expired or revoked.")
	}
	if err := s.ensureActive(ctx, grant.UserID, grant.TenantID); err != nil {
		return nil, err
	}
	models, err := s.platformModels(ctx)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, apperr.New(409, "platform_model_unavailable", "The platform has no available model for this account.")
	}
	now := s.now()
	key, err := s.keys.CreatePlatform(ctx, grant.TenantID, grant.UserID, accesskeys.CreateInput{
		Name: s.accessKeyName(grant.DeviceName), AllowedModels: models, ExpiresAt: timePointer(now.Add(s.cfg.AccessTokenTTL)),
	})
	if err != nil {
		return nil, err
	}
	newRefresh, err := secure.RandomURLToken(32)
	if err != nil {
		_ = s.keys.Revoke(ctx, grant.TenantID, grant.UserID, key.Key.ID)
		return nil, apperr.ErrInternal
	}
	newRefresh = "srt_" + newRefresh
	expiresAt := now.Add(s.cfg.RefreshTokenTTL)
	if err := s.store.RotateDesktopGrant(ctx, grant.ID, oldHash, key.Key.ID, s.hash("refresh", newRefresh), expiresAt, now); err != nil {
		_ = s.keys.Revoke(ctx, grant.TenantID, grant.UserID, key.Key.ID)
		return nil, apperr.New(400, "invalid_grant", "The refresh token was already used or revoked.")
	}
	return s.tokenSet(ctx, grant, key.Secret, newRefresh, now, expiresAt)
}

func (s *Service) Revoke(ctx context.Context, refreshToken string) error {
	if !strings.HasPrefix(strings.TrimSpace(refreshToken), "srt_") {
		return nil
	}
	grant, err := s.store.GetDesktopGrantByRefreshHash(ctx, s.hash("refresh", refreshToken))
	if err != nil {
		return nil
	}
	return s.store.RevokeDesktopGrant(ctx, grant.ID, s.now())
}

func (s *Service) RevokeGrant(ctx context.Context, userID, grantID string) error {
	grants, err := s.store.ListDesktopGrants(ctx, userID)
	if err != nil {
		return apperr.ErrInternal
	}
	for _, grant := range grants {
		if grant.ID == grantID {
			if err := s.store.RevokeDesktopGrant(ctx, grant.ID, s.now()); err != nil {
				return apperr.ErrInternal
			}
			return nil
		}
	}
	return apperr.ErrNotFound
}

func (s *Service) Grants(ctx context.Context, userID string) ([]GrantView, error) {
	grants, err := s.store.ListDesktopGrants(ctx, userID)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	result := make([]GrantView, 0, len(grants))
	for _, grant := range grants {
		result = append(result, GrantView{
			ID: grant.ID, DeviceName: grant.DeviceName, ClientID: grant.ClientID,
			CreatedAt: grant.CreatedAt, LastUsedAt: grant.LastUsedAt, RevokedAt: grant.RevokedAt,
			ExpiresAt: grant.RefreshExpiresAt,
		})
	}
	return result, nil
}

func (s *Service) issue(ctx context.Context, item *store.DeviceAuthorization, now time.Time) (*TokenSet, error) {
	models, err := s.platformModels(ctx)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, apperr.New(409, "platform_model_unavailable", "The platform has no available model for this account.")
	}
	key, err := s.keys.CreatePlatform(ctx, item.TenantID, item.UserID, accesskeys.CreateInput{
		Name: s.accessKeyName(item.DeviceName), AllowedModels: models, ExpiresAt: timePointer(now.Add(s.cfg.AccessTokenTTL)),
	})
	if err != nil {
		return nil, err
	}
	refresh, err := secure.RandomURLToken(32)
	if err != nil {
		_ = s.keys.Revoke(ctx, item.TenantID, item.UserID, key.Key.ID)
		return nil, apperr.ErrInternal
	}
	refresh = "srt_" + refresh
	grant := &store.DesktopGrant{
		ID: ids.New("dg_"), DeviceAuthorizationID: item.ID, UserID: item.UserID, TenantID: item.TenantID,
		ClientID: item.ClientID, DeviceName: item.DeviceName, AccessKeyID: key.Key.ID,
		RefreshTokenHash: s.hash("refresh", refresh), RefreshExpiresAt: now.Add(s.cfg.RefreshTokenTTL),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreateDesktopGrant(ctx, grant); err != nil {
		_ = s.keys.Revoke(ctx, item.TenantID, item.UserID, key.Key.ID)
		return nil, apperr.ErrInternal
	}
	return s.tokenSet(ctx, grant, key.Secret, refresh, now, grant.RefreshExpiresAt)
}

func (s *Service) tokenSet(ctx context.Context, grant *store.DesktopGrant, accessToken, refreshToken string,
	now, refreshExpiresAt time.Time,
) (*TokenSet, error) {
	user, err := s.store.GetUserByID(ctx, grant.UserID)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	return &TokenSet{
		AccessToken: accessToken, RefreshToken: refreshToken, TokenType: "Bearer",
		ExpiresIn: int(s.cfg.AccessTokenTTL.Seconds()), Scope: Scope, GrantID: grant.ID,
		ExpiresAt: now.Add(s.cfg.AccessTokenTTL),
		Gateway:   Gateway{BaseURL: s.cfg.GatewayBaseURL, WireAPI: "responses"},
		Account:   Account{UserID: grant.UserID, TenantID: grant.TenantID, Email: user.Email},
	}, nil
}

func (s *Service) pendingAuthorization(ctx context.Context, id string) (*store.DeviceAuthorization, error) {
	item, err := s.store.GetDeviceAuthorization(ctx, strings.TrimSpace(id))
	if err != nil || item.Status != store.DeviceAuthorizationPending || !item.ExpiresAt.After(s.now()) {
		return nil, apperr.New(404, "authorization_not_found", "This authorization request was not found or has expired.")
	}
	return item, nil
}

func (s *Service) platformModels(ctx context.Context) ([]string, error) {
	routes, err := modelcatalog.AvailableRoutes(ctx, s.store, "", store.CredentialSourcePlatform)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	models := make([]string, 0, len(routes))
	for _, route := range routes {
		if route.PricingVersion < 1 {
			continue
		}
		models = append(models, route.PublicModelID)
	}
	return models, nil
}

func (s *Service) ensureActive(ctx context.Context, userID, tenantID string) error {
	user, err := s.store.GetUserByID(ctx, userID)
	if err != nil || user.Status != store.UserActive {
		return apperr.New(403, "user_inactive", "This account is not active.")
	}
	tenant, err := s.store.GetPersonalTenant(ctx, userID)
	if err != nil || tenant.ID != tenantID || tenant.Status != store.TenantActive {
		return apperr.New(403, "tenant_inactive", "This workspace is not active.")
	}
	return nil
}

func (s *Service) hash(domain, value string) []byte {
	return secure.HMAC(s.hmacSecret, []byte(domain+"\x00"+value))
}

func (s *Service) accessKeyName(deviceName string) string {
	return truncateRunes("Syntropy Desktop · "+strings.TrimSpace(deviceName), 100)
}

func validateRedirectURI(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "http" || parsed.User != nil || parsed.Path != "/oauth/callback" ||
		parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Host == "" {
		return errors.New("invalid redirect")
	}
	host := strings.ToLower(parsed.Hostname())
	ip := net.ParseIP(host)
	if host != "localhost" && host != "127.0.0.1" && !(ip != nil && ip.IsLoopback()) {
		return errors.New("redirect host is not loopback")
	}
	n, err := strconv.Atoi(parsed.Port())
	if err != nil || n < 1 || n > 65535 {
		return errors.New("redirect port is invalid")
	}
	return nil
}

func invalidGrant() error {
	return apperr.New(400, "invalid_grant", "The authorization code or verifier is invalid.")
}

func truncateRunes(value string, max int) string {
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	return string([]rune(value)[:max])
}

func timePointer(value time.Time) *time.Time { return &value }
