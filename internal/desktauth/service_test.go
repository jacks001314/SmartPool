package desktauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/syntropy/model-gateway/internal/accesskeys"
	"github.com/syntropy/model-gateway/internal/store"
	storememory "github.com/syntropy/model-gateway/internal/store/memory"
)

func TestAuthorizationCodeRefreshAndRevoke(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	db := newDesktopAuthStore(t, now)
	keyService := accesskeys.New(db, []byte("01234567890123456789012345678901"))
	service, err := New(db, keyService, []byte("01234567890123456789012345678901"), Config{
		ConsoleOrigin: "https://console.example.test", GatewayBaseURL: "https://api.example.test/v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }

	verifier := strings.Repeat("a", 43)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	start, err := service.Start(ctx, StartInput{
		ClientID: ClientID, ClientVersion: "0.5.35", DeviceName: "Windows · workstation",
		RedirectURI: "http://127.0.0.1:54321/oauth/callback", CodeChallenge: challenge,
		CodeChallengeMethod: "S256", State: strings.Repeat("s", 43),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(start.AuthorizeURL, "https://console.example.test/authorize?authorization_id=") {
		t.Fatalf("authorize URL = %q", start.AuthorizeURL)
	}
	info, err := service.Info(ctx, start.AuthorizationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Models) != 2 || info.Models[0] != "deepseek/deepseek-chat" || info.Models[1] != "deepseek/unpriced" {
		t.Fatalf("platform models = %#v, want all enabled routes", info.Models)
	}
	approval, err := service.Approve(ctx, start.AuthorizationID, "usr_test", "ten_test")
	if err != nil {
		t.Fatal(err)
	}
	redirect, err := url.Parse(approval.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	code := redirect.Query().Get("code")
	if code == "" || redirect.Query().Get("state") != strings.Repeat("s", 43) {
		t.Fatalf("redirect = %q", approval.RedirectURL)
	}
	tokens, err := service.Exchange(ctx, ExchangeInput{
		Code: code, CodeVerifier: verifier, RedirectURI: "http://127.0.0.1:54321/oauth/callback",
	})
	if err != nil {
		t.Fatal(err)
	}
	keys, err := db.ListAccessKeys(ctx, "ten_test", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 0 {
		t.Fatalf("platform access tokens leaked through the owned key list: %#v", keys)
	}
	if !strings.HasPrefix(tokens.AccessToken, accesskeys.SecretPrefixValue) || !strings.HasPrefix(tokens.RefreshToken, "srt_") {
		t.Fatal("token formats are invalid")
	}
	if tokens.Gateway.BaseURL != "https://api.example.test/v1" || tokens.Account.TenantID != "ten_test" {
		t.Fatalf("unexpected token payload: %#v", tokens)
	}

	refreshed, err := service.Refresh(ctx, tokens.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.AccessToken == tokens.AccessToken || refreshed.RefreshToken == tokens.RefreshToken {
		t.Fatal("refresh did not rotate both tokens")
	}
	if _, err := service.Refresh(ctx, tokens.RefreshToken); err == nil {
		t.Fatal("used refresh token was accepted")
	}
	oldHash, _ := accesskeys.Hash([]byte("01234567890123456789012345678901"), tokens.AccessToken)
	if _, err := db.FindAccessKeyByHash(ctx, oldHash); !errors.Is(err, store.ErrRevoked) {
		t.Fatalf("old access token error = %v, want revoked", err)
	}

	if err := service.Revoke(ctx, refreshed.RefreshToken); err != nil {
		t.Fatal(err)
	}
	newHash, _ := accesskeys.Hash([]byte("01234567890123456789012345678901"), refreshed.AccessToken)
	if _, err := db.FindAccessKeyByHash(ctx, newHash); !errors.Is(err, store.ErrRevoked) {
		t.Fatalf("revoked access token error = %v, want revoked", err)
	}
}

func TestAuthorizationRejectsPKKETamperingAndReplay(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	db := newDesktopAuthStore(t, now)
	keyService := accesskeys.New(db, []byte("01234567890123456789012345678901"))
	service, err := New(db, keyService, []byte("01234567890123456789012345678901"), Config{
		ConsoleOrigin: "https://console.example.test", GatewayBaseURL: "https://api.example.test/v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }

	verifier := strings.Repeat("b", 43)
	sum := sha256.Sum256([]byte(verifier))
	start, err := service.Start(ctx, StartInput{
		ClientID: ClientID, DeviceName: "Windows", RedirectURI: "http://127.0.0.1:43123/oauth/callback",
		CodeChallenge: base64.RawURLEncoding.EncodeToString(sum[:]), CodeChallengeMethod: "S256",
		State: strings.Repeat("t", 43),
	})
	if err != nil {
		t.Fatal(err)
	}
	approval, err := service.Approve(ctx, start.AuthorizationID, "usr_test", "ten_test")
	if err != nil {
		t.Fatal(err)
	}
	redirect, _ := url.Parse(approval.RedirectURL)
	code := redirect.Query().Get("code")
	if _, err := service.Exchange(ctx, ExchangeInput{Code: code, CodeVerifier: strings.Repeat("c", 43), RedirectURI: "http://127.0.0.1:43123/oauth/callback"}); err == nil {
		t.Fatal("wrong verifier was accepted")
	}
	if _, err := service.Exchange(ctx, ExchangeInput{Code: code, CodeVerifier: verifier, RedirectURI: "http://127.0.0.1:43123/oauth/callback"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Exchange(ctx, ExchangeInput{Code: code, CodeVerifier: verifier, RedirectURI: "http://127.0.0.1:43123/oauth/callback"}); err == nil {
		t.Fatal("authorization code replay was accepted")
	}
}

func TestStartRejectsNonLoopbackCallback(t *testing.T) {
	db := newDesktopAuthStore(t, time.Now().UTC())
	keyService := accesskeys.New(db, []byte("01234567890123456789012345678901"))
	service, _ := New(db, keyService, []byte("01234567890123456789012345678901"), Config{
		ConsoleOrigin: "https://console.example.test", GatewayBaseURL: "https://api.example.test/v1",
	})
	_, err := service.Start(context.Background(), StartInput{
		ClientID: ClientID, DeviceName: "Windows", RedirectURI: "https://evil.example/callback",
		CodeChallenge: strings.Repeat("a", 43), CodeChallengeMethod: "S256", State: strings.Repeat("s", 43),
	})
	if err == nil {
		t.Fatal("non-loopback redirect was accepted")
	}
}

func newDesktopAuthStore(t *testing.T, now time.Time) *storememory.Store {
	t.Helper()
	ctx := context.Background()
	db := storememory.New()
	user := &store.User{
		ID: "usr_test", Email: "user@example.com", DisplayName: "Desktop User", Status: store.UserActive,
		EmailVerifiedAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	tenant := &store.Tenant{
		ID: "ten_test", Kind: "personal", Name: "Desktop User", Status: store.TenantActive,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := db.CreateUser(ctx, user, tenant, &store.TenantMember{
		TenantID: tenant.ID, UserID: user.ID, Role: "owner", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	connection := &store.ProviderConnection{
		ID: "con_platform", TenantID: tenant.ID, UserID: user.ID, Scope: store.ConnectionScopePlatform,
		Provider: "deepseek", Label: "Platform DeepSeek", AuthKind: "api_key",
		BaseURL: "https://api.deepseek.com/v1", Status: store.ConnectionActive, Enabled: true,
		EncryptedSecret: []byte("ciphertext"), SecretNonce: []byte("nonce"), EncryptionKeyVersion: 1,
		SecretPrefix: "sk-pl", SecretLast4: "test", CreatedAt: now, UpdatedAt: now,
	}
	if err := db.CreateConnection(ctx, connection); err != nil {
		t.Fatal(err)
	}
	if err := db.ReplaceConnectionModels(ctx, connection.ID, []string{"deepseek-chat", "unpriced"}, now); err != nil {
		t.Fatal(err)
	}
	db.SeedModelRoutes(store.ModelRoute{
		PublicModelID: "deepseek/deepseek-chat", Provider: "deepseek", UpstreamModelID: "deepseek-chat",
		DisplayName: "DeepSeek Chat", Enabled: true, ContextWindow: 128000, PricingVersion: 1,
		CreatedAt: now, UpdatedAt: now,
	}, store.ModelRoute{
		PublicModelID: "deepseek/unpriced", Provider: "deepseek", UpstreamModelID: "unpriced",
		DisplayName: "Unpriced", Enabled: true, ContextWindow: 128000, PricingVersion: 0,
		CreatedAt: now, UpdatedAt: now,
	})
	return db
}
