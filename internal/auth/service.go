package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/ids"
	"github.com/syntropy/model-gateway/internal/secure"
	"github.com/syntropy/model-gateway/internal/store"
)

type AttemptLimiter interface {
	Allow(ctx context.Context, scope, subject string, limit int, window time.Duration) (bool, error)
}

type EmailDelivery interface {
	SendVerification(ctx context.Context, recipient, token string) error
	SendPasswordReset(ctx context.Context, recipient, token string) error
}

type Option func(*Service)

func WithEmailDelivery(delivery EmailDelivery) Option {
	return func(service *Service) {
		service.email = delivery
	}
}

type Service struct {
	store           store.Store
	sessionSecret   []byte
	sessionTTL      time.Duration
	limiter         AttemptLimiter
	email           EmailDelivery
	exposeDevTokens bool
	dummyHash       string
	now             func() time.Time
}

type RegisterInput struct {
	Email       string
	Password    string
	DisplayName string
	ClientIP    string
}

type RegisterResult struct {
	VerificationToken string `json:"verification_token,omitempty"`
}

type LoginInput struct {
	Email     string
	Password  string
	ClientIP  string
	UserAgent string
}

type OAuthLoginInput struct {
	Provider    string
	Subject     string
	Email       string
	Login       string
	DisplayName string
	ClientIP    string
	UserAgent   string
	AllowSignup bool
}

type LoginResult struct {
	SessionToken string
	CSRF         string
	Context      store.SessionContext
}

func NewService(st store.Store, sessionSecret []byte, sessionTTL time.Duration, limiter AttemptLimiter, exposeDevTokens bool, options ...Option) (*Service, error) {
	if len(sessionSecret) < 32 {
		return nil, errors.New("session secret must be at least 32 bytes")
	}
	if sessionTTL < time.Hour {
		return nil, errors.New("session TTL is too short")
	}
	dummyHash, err := secure.HashPassword("dummy-password-that-is-never-valid-123")
	if err != nil {
		return nil, err
	}
	service := &Service{
		store:           st,
		sessionSecret:   append([]byte(nil), sessionSecret...),
		sessionTTL:      sessionTTL,
		limiter:         limiter,
		exposeDevTokens: exposeDevTokens,
		dummyHash:       dummyHash,
		now:             func() time.Time { return time.Now().UTC() },
	}
	for _, option := range options {
		option(service)
	}
	return service, nil
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (RegisterResult, error) {
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return RegisterResult{}, apperr.WithParam(400, "invalid_email", "Enter a valid email address.", "email")
	}
	displayName, err := NormalizeDisplayName(in.DisplayName)
	if err != nil {
		return RegisterResult{}, apperr.WithParam(400, "invalid_display_name", "Display name must be between 1 and 100 characters.", "display_name")
	}
	if err := ValidatePassword(in.Password); err != nil {
		return RegisterResult{}, apperr.WithParam(400, "weak_password", err.Error(), "password")
	}
	if err := s.checkLimit(ctx, "register-ip", strings.TrimSpace(in.ClientIP), 30, time.Hour); err != nil {
		return RegisterResult{}, err
	}
	if err := s.checkLimit(ctx, "register", email+"|"+strings.TrimSpace(in.ClientIP), 5, time.Hour); err != nil {
		return RegisterResult{}, err
	}
	now := s.now()
	existing, err := s.store.GetUserByEmail(ctx, email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return RegisterResult{}, apperr.ErrInternal
	}
	if existing == nil {
		passwordHash, err := secure.HashPassword(in.Password)
		if err != nil {
			return RegisterResult{}, apperr.ErrInternal
		}
		user := &store.User{
			ID:           ids.New("usr_"),
			Email:        email,
			DisplayName:  displayName,
			PasswordHash: passwordHash,
			Status:       store.UserPending,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		tenant := &store.Tenant{
			ID:        ids.New("ten_"),
			Kind:      "personal",
			Name:      displayName + " 的个人空间",
			Status:    store.TenantActive,
			CreatedAt: now,
			UpdatedAt: now,
		}
		member := &store.TenantMember{
			TenantID:  tenant.ID,
			UserID:    user.ID,
			Role:      "owner",
			CreatedAt: now,
		}
		if err := s.store.CreateUser(ctx, user, tenant, member); err != nil {
			if errors.Is(err, store.ErrConflict) {
				return RegisterResult{}, nil
			}
			return RegisterResult{}, apperr.ErrInternal
		}
		existing = user
	} else {
		_, _ = secure.VerifyPassword(s.dummyHash, in.Password)
	}
	if existing.Status == store.UserSuspended || existing.Status == store.UserDeleted {
		return RegisterResult{}, nil
	}
	if existing.EmailVerifiedAt != nil {
		return RegisterResult{}, nil
	}
	token, err := secure.RandomURLToken(32)
	if err != nil {
		return RegisterResult{}, apperr.ErrInternal
	}
	record := &store.OneTimeToken{
		ID:        ids.New("tok_"),
		UserID:    existing.ID,
		Purpose:   store.PurposeEmailVerification,
		TokenHash: secure.HashToken(token),
		ExpiresAt: now.Add(24 * time.Hour),
		CreatedAt: now,
	}
	if err := s.store.CreateOneTimeToken(ctx, record); err != nil {
		return RegisterResult{}, apperr.ErrInternal
	}
	if s.email != nil {
		if err := s.email.SendVerification(ctx, email, token); err != nil {
			return RegisterResult{}, apperr.New(503, "email_delivery_failed", "The verification email could not be sent. Please retry shortly.")
		}
	}
	result := RegisterResult{}
	if s.exposeDevTokens {
		result.VerificationToken = token
	}
	return result, nil
}

func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	if strings.TrimSpace(token) == "" {
		return apperr.WithParam(400, "invalid_token", "The verification token is invalid or expired.", "token")
	}
	userID, err := s.store.ConsumeOneTimeToken(ctx, secure.HashToken(strings.TrimSpace(token)), store.PurposeEmailVerification, s.now())
	if err != nil {
		return apperr.WithParam(400, "invalid_token", "The verification token is invalid or expired.", "token")
	}
	if err := s.store.MarkEmailVerified(ctx, userID, s.now()); err != nil {
		return apperr.ErrInternal
	}
	return nil
}

func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		s.equalizePassword(in.Password)
		return LoginResult{}, apperr.ErrInvalidCredentials
	}
	if err := s.checkLimit(ctx, "login", strings.ToLower(email)+"|"+in.ClientIP, 10, 15*time.Minute); err != nil {
		return LoginResult{}, err
	}
	user, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.equalizePassword(in.Password)
			return LoginResult{}, apperr.ErrInvalidCredentials
		}
		return LoginResult{}, apperr.ErrInternal
	}
	ok, err := secure.VerifyPassword(user.PasswordHash, in.Password)
	if err != nil || !ok {
		return LoginResult{}, apperr.ErrInvalidCredentials
	}
	if user.EmailVerifiedAt == nil {
		return LoginResult{}, apperr.ErrEmailNotVerified
	}
	if user.Status == store.UserSuspended || user.Status == store.UserDeleted {
		return LoginResult{}, apperr.ErrUserSuspended
	}
	if user.Status != store.UserActive {
		return LoginResult{}, apperr.ErrAuthenticationRequired
	}
	return s.createSession(ctx, user, in.ClientIP, in.UserAgent)
}

func (s *Service) LoginOAuth(ctx context.Context, in OAuthLoginInput) (LoginResult, error) {
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	subject := strings.TrimSpace(in.Subject)
	if provider == "" || subject == "" {
		return LoginResult{}, apperr.New(400, "oauth_invalid_account", "The external account is invalid.")
	}
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return LoginResult{}, apperr.New(400, "oauth_invalid_email", "The external account has no valid email address.")
	}
	if err := s.checkLimit(ctx, "oauth-login", provider+"|"+strings.TrimSpace(in.ClientIP), 30, 15*time.Minute); err != nil {
		return LoginResult{}, err
	}
	now := s.now()
	identity, err := s.store.GetExternalIdentity(ctx, provider, subject)
	var user *store.User
	switch {
	case err == nil:
		user, err = s.store.GetUserByID(ctx, identity.UserID)
		if err != nil {
			return LoginResult{}, apperr.ErrInternal
		}
		identity.Email = email
		identity.Login = truncateRunes(strings.TrimSpace(in.Login), 100)
		identity.UpdatedAt = now
		_ = s.store.UpdateExternalIdentity(ctx, identity)
	case errors.Is(err, store.ErrNotFound):
		user, err = s.store.GetUserByEmail(ctx, email)
		switch {
		case err == nil:
			identity = &store.ExternalIdentity{
				Provider: provider, Subject: subject, UserID: user.ID, Email: email,
				Login: truncateRunes(strings.TrimSpace(in.Login), 100), CreatedAt: now, UpdatedAt: now,
			}
			if err := s.store.CreateExternalIdentity(ctx, identity); err != nil {
				if !errors.Is(err, store.ErrConflict) {
					return LoginResult{}, apperr.ErrInternal
				}
				linked, lookupErr := s.store.GetExternalIdentity(ctx, provider, subject)
				if lookupErr != nil {
					return LoginResult{}, apperr.New(409, "oauth_identity_conflict", "This external account cannot be linked.")
				}
				user, lookupErr = s.store.GetUserByID(ctx, linked.UserID)
				if lookupErr != nil {
					return LoginResult{}, apperr.ErrInternal
				}
			}
		case errors.Is(err, store.ErrNotFound):
			if !in.AllowSignup {
				return LoginResult{}, apperr.New(403, "oauth_signup_disabled", "No existing account is linked to this external identity.")
			}
			displayName := externalDisplayName(provider, in.DisplayName, in.Login)
			user = &store.User{
				ID: ids.New("usr_"), Email: email, DisplayName: displayName,
				Status: store.UserActive, EmailVerifiedAt: &now, CreatedAt: now, UpdatedAt: now,
			}
			tenant := &store.Tenant{
				ID: ids.New("ten_"), Kind: "personal", Name: displayName + " 的个人空间",
				Status: store.TenantActive, CreatedAt: now, UpdatedAt: now,
			}
			member := &store.TenantMember{TenantID: tenant.ID, UserID: user.ID, Role: "owner", CreatedAt: now}
			identity = &store.ExternalIdentity{
				Provider: provider, Subject: subject, UserID: user.ID, Email: email,
				Login: truncateRunes(strings.TrimSpace(in.Login), 100), CreatedAt: now, UpdatedAt: now,
			}
			if err := s.store.CreateExternalUser(ctx, identity, user, tenant, member); err != nil {
				if !errors.Is(err, store.ErrConflict) {
					return LoginResult{}, apperr.ErrInternal
				}
				linked, lookupErr := s.store.GetExternalIdentity(ctx, provider, subject)
				if lookupErr != nil {
					return LoginResult{}, apperr.ErrInternal
				}
				user, lookupErr = s.store.GetUserByID(ctx, linked.UserID)
				if lookupErr != nil {
					return LoginResult{}, apperr.ErrInternal
				}
			}
		default:
			return LoginResult{}, apperr.ErrInternal
		}
	default:
		return LoginResult{}, apperr.ErrInternal
	}
	if user == nil {
		return LoginResult{}, apperr.ErrInternal
	}
	if user.Status == store.UserSuspended || user.Status == store.UserDeleted {
		return LoginResult{}, apperr.ErrUserSuspended
	}
	if user.EmailVerifiedAt == nil {
		if err := s.store.MarkEmailVerified(ctx, user.ID, now); err != nil {
			return LoginResult{}, apperr.ErrInternal
		}
		user, err = s.store.GetUserByID(ctx, user.ID)
		if err != nil {
			return LoginResult{}, apperr.ErrInternal
		}
	}
	if user.Status != store.UserActive {
		return LoginResult{}, apperr.ErrAuthenticationRequired
	}
	return s.createSession(ctx, user, in.ClientIP, in.UserAgent)
}

func (s *Service) createSession(ctx context.Context, user *store.User, clientIP, userAgent string) (LoginResult, error) {
	tenant, err := s.store.GetPersonalTenant(ctx, user.ID)
	if err != nil {
		return LoginResult{}, apperr.ErrInternal
	}
	if tenant.Status != store.TenantActive {
		return LoginResult{}, apperr.New(403, "tenant_suspended", "This workspace is suspended.")
	}
	now := s.now()
	token, err := secure.RandomURLToken(32)
	if err != nil {
		return LoginResult{}, apperr.ErrInternal
	}
	session := &store.Session{
		ID: ids.New("ses_"), UserID: user.ID, TokenHash: secure.HashToken(token),
		IPHash:    secure.HMAC(s.sessionSecret, []byte("ip:"+clientIP)),
		UserAgent: truncateRunes(strings.TrimSpace(userAgent), 256),
		ExpiresAt: now.Add(s.sessionTTL), LastSeenAt: now, CreatedAt: now,
	}
	if err := s.store.CreateSession(ctx, session); err != nil {
		return LoginResult{}, apperr.ErrInternal
	}
	if err := s.store.UpdateLastLogin(ctx, user.ID, now); err != nil {
		return LoginResult{}, apperr.ErrInternal
	}
	user.LastLoginAt = &now
	safeUser := *user
	safeUser.PasswordHash = ""
	return LoginResult{
		SessionToken: token,
		CSRF:         s.CSRFForToken(token),
		Context:      store.SessionContext{Session: *session, User: safeUser, Tenant: *tenant},
	}, nil
}

func externalDisplayName(provider string, values ...string) string {
	for _, value := range values {
		if name, err := NormalizeDisplayName(value); err == nil {
			return name
		}
	}
	switch provider {
	case "github":
		return "GitHub 用户"
	case "google":
		return "Google 用户"
	default:
		return "Syntropy 用户"
	}
}

func (s *Service) Session(ctx context.Context, token string) (*store.SessionContext, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, apperr.ErrAuthenticationRequired
	}
	now := s.now()
	sessionCtx, err := s.store.GetSession(ctx, secure.HashToken(token), now)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, apperr.ErrAuthenticationRequired
		}
		return nil, apperr.ErrInternal
	}
	if sessionCtx.User.Status == store.UserSuspended || sessionCtx.User.Status == store.UserDeleted {
		return nil, apperr.ErrUserSuspended
	}
	if sessionCtx.User.Status != store.UserActive || sessionCtx.Tenant.Status != store.TenantActive {
		return nil, apperr.ErrAuthenticationRequired
	}
	sessionCtx.User.PasswordHash = ""
	_ = s.store.TouchSession(ctx, sessionCtx.Session.ID, now)
	return sessionCtx, nil
}

func (s *Service) Logout(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	return s.store.RevokeSession(ctx, sessionID, s.now())
}

func (s *Service) RequestPasswordReset(ctx context.Context, email string) (string, error) {
	normalized, err := NormalizeEmail(email)
	if err != nil {
		return "", nil
	}
	if err := s.checkLimit(ctx, "password-reset", normalized, 5, time.Hour); err != nil {
		return "", err
	}
	user, err := s.store.GetUserByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", nil
		}
		return "", apperr.ErrInternal
	}
	if user.Status == store.UserSuspended || user.Status == store.UserDeleted || user.EmailVerifiedAt == nil {
		return "", nil
	}
	now := s.now()
	token, err := secure.RandomURLToken(32)
	if err != nil {
		return "", apperr.ErrInternal
	}
	record := &store.OneTimeToken{
		ID:        ids.New("tok_"),
		UserID:    user.ID,
		Purpose:   store.PurposePasswordReset,
		TokenHash: secure.HashToken(token),
		ExpiresAt: now.Add(30 * time.Minute),
		CreatedAt: now,
	}
	if err := s.store.CreateOneTimeToken(ctx, record); err != nil {
		return "", apperr.ErrInternal
	}
	if s.email != nil {
		_ = s.email.SendPasswordReset(ctx, normalized, token)
	}
	if s.exposeDevTokens {
		return token, nil
	}
	return "", nil
}

func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return apperr.WithParam(400, "weak_password", err.Error(), "password")
	}
	if strings.TrimSpace(token) == "" {
		return apperr.WithParam(400, "invalid_token", "The reset token is invalid or expired.", "token")
	}
	now := s.now()
	userID, err := s.store.ConsumeOneTimeToken(ctx, secure.HashToken(strings.TrimSpace(token)), store.PurposePasswordReset, now)
	if err != nil {
		return apperr.WithParam(400, "invalid_token", "The reset token is invalid or expired.", "token")
	}
	hash, err := secure.HashPassword(newPassword)
	if err != nil {
		return apperr.ErrInternal
	}
	if err := s.store.UpdateUserPassword(ctx, userID, hash, now); err != nil {
		return apperr.ErrInternal
	}
	return s.store.RevokeOtherSessions(ctx, userID, "", now)
}

func (s *Service) ChangePassword(ctx context.Context, userID, sessionID, currentPassword, newPassword string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return apperr.WithParam(400, "weak_password", err.Error(), "password")
	}
	user, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return apperr.ErrInternal
	}
	ok, err := secure.VerifyPassword(user.PasswordHash, currentPassword)
	if err != nil || !ok {
		return apperr.WithParam(400, "invalid_current_password", "The current password is incorrect.", "current_password")
	}
	hash, err := secure.HashPassword(newPassword)
	if err != nil {
		return apperr.ErrInternal
	}
	now := s.now()
	if err := s.store.UpdateUserPassword(ctx, userID, hash, now); err != nil {
		return apperr.ErrInternal
	}
	return s.store.RevokeOtherSessions(ctx, userID, sessionID, now)
}

func (s *Service) UpdateProfile(ctx context.Context, userID, displayName string) error {
	name, err := NormalizeDisplayName(displayName)
	if err != nil {
		return apperr.WithParam(400, "invalid_display_name", "Display name must be between 1 and 100 characters.", "display_name")
	}
	return s.store.UpdateUserProfile(ctx, userID, name, s.now())
}

func (s *Service) ListSessions(ctx context.Context, userID string) ([]store.Session, error) {
	return s.store.ListSessions(ctx, userID)
}

func (s *Service) RevokeSession(ctx context.Context, userID, sessionID string) error {
	sessions, err := s.store.ListSessions(ctx, userID)
	if err != nil {
		return apperr.ErrInternal
	}
	for _, session := range sessions {
		if session.ID == sessionID {
			return s.store.RevokeSession(ctx, session.ID, s.now())
		}
	}
	return apperr.ErrNotFound
}

func (s *Service) CSRFForToken(sessionToken string) string {
	if sessionToken == "" {
		return ""
	}
	return fmt.Sprintf("%x", secure.HMAC(s.sessionSecret, []byte("csrf:"+sessionToken)))
}

func (s *Service) ValidCSRF(sessionToken, csrfToken string) bool {
	if sessionToken == "" || csrfToken == "" {
		return false
	}
	expected := s.CSRFForToken(sessionToken)
	return secure.Equal([]byte(expected), []byte(csrfToken))
}

func (s *Service) checkLimit(ctx context.Context, scope, subject string, limit int, window time.Duration) error {
	if s.limiter == nil {
		return nil
	}
	ok, err := s.limiter.Allow(ctx, scope, subject, limit, window)
	if err != nil {
		return apperr.ErrTemporarilyUnavailable
	}
	if !ok {
		return apperr.ErrRateLimited
	}
	return nil
}

func (s *Service) equalizePassword(password string) {
	_, _ = secure.VerifyPassword(s.dummyHash, password)
}

func NormalizeEmail(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || len(value) > 254 || strings.ContainsAny(value, "\r\n") {
		return "", errors.New("invalid email")
	}
	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Address != value || parsed.Name != "" {
		return "", errors.New("invalid email")
	}
	normalized := strings.ToLower(parsed.Address)
	if strings.Count(normalized, "@") != 1 {
		return "", errors.New("invalid email")
	}
	return normalized, nil
}

func NormalizeDisplayName(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > 100 || strings.ContainsAny(value, "\r\n\x00") {
		return "", errors.New("invalid display name")
	}
	return value, nil
}

func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < 10 {
		return errors.New("Password must be at least 10 characters.")
	}
	if len(password) > 256 {
		return errors.New("Password is too long.")
	}
	var hasLetter, hasDigit bool
	for _, r := range password {
		if unicode.IsLetter(r) {
			hasLetter = true
		}
		if unicode.IsDigit(r) {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return errors.New("Password must contain at least one letter and one number.")
	}
	return nil
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}
