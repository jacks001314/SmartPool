package accesskeys

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/ids"
	"github.com/syntropy/model-gateway/internal/modelcatalog"
	"github.com/syntropy/model-gateway/internal/store"
)

type Service struct {
	store      store.Store
	hmacSecret []byte
	now        func() time.Time
}

type CreateInput struct {
	Name                string
	AllowedModels       []string
	MonthlyBudgetMicros *int64
	RPMLimit            *int
	ConcurrencyLimit    *int
	ExpiresAt           *time.Time
}

type CreateResult struct {
	Key    store.AccessKey
	Secret string
}

func New(st store.Store, hmacSecret []byte) *Service {
	return &Service{store: st, hmacSecret: append([]byte(nil), hmacSecret...), now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) Create(ctx context.Context, tenantID, userID string, input CreateInput) (*CreateResult, error) {
	return s.create(ctx, tenantID, userID, input, store.CredentialSourceOwned)
}

func (s *Service) CreatePlatform(ctx context.Context, tenantID, userID string, input CreateInput) (*CreateResult, error) {
	return s.create(ctx, tenantID, userID, input, store.CredentialSourcePlatform)
}

func (s *Service) create(ctx context.Context, tenantID, userID string, input CreateInput, credentialSource string) (*CreateResult, error) {
	name, err := validateName(input.Name)
	if err != nil {
		return nil, apperr.WithParam(400, "invalid_name", "Key name must be between 1 and 100 characters.", "name")
	}
	models, err := s.validateModels(ctx, tenantID, input.AllowedModels, credentialSource)
	if err != nil {
		return nil, err
	}
	if err := validateLimits(input.MonthlyBudgetMicros, input.RPMLimit, input.ConcurrencyLimit, input.ExpiresAt, s.now()); err != nil {
		return nil, err
	}
	generated, err := Generate(s.hmacSecret)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	now := s.now()
	key := &store.AccessKey{
		ID: ids.New("key_"), TenantID: tenantID, UserID: userID, Name: name,
		KeyPrefix: generated.Prefix, KeyHash: generated.Hash, SecretLast4: generated.Last4,
		AllowedModels: models, CredentialSource: credentialSource, MonthlyBudgetMicros: input.MonthlyBudgetMicros,
		RPMLimit: input.RPMLimit, ConcurrencyLimit: input.ConcurrencyLimit,
		ExpiresAt: input.ExpiresAt, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreateAccessKey(ctx, key); err != nil {
		return nil, apperr.ErrInternal
	}
	s.audit(ctx, userID, "access_key.created", key.ID, "Access key created.")
	copy := *key
	copy.KeyHash = nil
	return &CreateResult{Key: copy, Secret: generated.Secret}, nil
}

func (s *Service) List(ctx context.Context, tenantID string) ([]store.AccessKey, error) {
	keys, err := s.store.ListAccessKeys(ctx, tenantID, monthStart(s.now()))
	if err != nil {
		return nil, apperr.ErrInternal
	}
	for index := range keys {
		keys[index].KeyHash = nil
	}
	return keys, nil
}

func (s *Service) Get(ctx context.Context, tenantID, id string) (*store.AccessKey, error) {
	key, err := s.store.GetAccessKey(ctx, tenantID, id, monthStart(s.now()))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, apperr.ErrNotFound
		}
		return nil, apperr.ErrInternal
	}
	key.KeyHash = nil
	return key, nil
}

func (s *Service) Update(ctx context.Context, tenantID, userID, id string, input CreateInput) (*store.AccessKey, error) {
	name, err := validateName(input.Name)
	if err != nil {
		return nil, apperr.WithParam(400, "invalid_name", "Key name must be between 1 and 100 characters.", "name")
	}
	models, err := s.validateModels(ctx, tenantID, input.AllowedModels, store.CredentialSourceOwned)
	if err != nil {
		return nil, err
	}
	if err := validateLimits(input.MonthlyBudgetMicros, input.RPMLimit, input.ConcurrencyLimit, input.ExpiresAt, s.now()); err != nil {
		return nil, err
	}
	if err := s.store.UpdateAccessKey(ctx, tenantID, id, store.AccessKeyUpdate{
		Name: name, AllowedModels: models, MonthlyBudgetMicros: input.MonthlyBudgetMicros,
		RPMLimit: input.RPMLimit, ConcurrencyLimit: input.ConcurrencyLimit, ExpiresAt: input.ExpiresAt,
	}, s.now()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, apperr.ErrNotFound
		}
		return nil, apperr.ErrInternal
	}
	s.audit(ctx, userID, "access_key.updated", id, "Access key settings updated.")
	return s.Get(ctx, tenantID, id)
}

func (s *Service) Revoke(ctx context.Context, tenantID, userID, id string) error {
	if err := s.store.RevokeAccessKey(ctx, tenantID, id, s.now()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperr.ErrNotFound
		}
		return apperr.ErrInternal
	}
	s.audit(ctx, userID, "access_key.revoked", id, "Access key revoked.")
	return nil
}

func (s *Service) Delete(ctx context.Context, tenantID, userID, id string) error {
	if err := s.store.DeleteAccessKey(ctx, tenantID, id, s.now()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperr.ErrNotFound
		}
		return apperr.ErrInternal
	}
	s.audit(ctx, userID, "access_key.deleted", id, "Access key metadata deleted.")
	return nil
}

func (s *Service) validateModels(ctx context.Context, tenantID string, raw []string, credentialSource string) ([]string, error) {
	routes, err := modelcatalog.AvailableRoutes(ctx, s.store, tenantID, credentialSource)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	available := make(map[string]bool, len(routes))
	for _, route := range routes {
		available[route.PublicModelID] = true
	}
	seen := map[string]bool{}
	result := make([]string, 0, len(raw))
	for _, item := range raw {
		model := strings.TrimSpace(item)
		if model == "" || model == "全部可用模型" {
			continue
		}
		if seen[model] {
			continue
		}
		if !available[model] {
			return nil, apperr.WithParam(400, "model_not_found", "One of the selected models is not available.", "allowed_models")
		}
		seen[model] = true
		result = append(result, model)
	}
	return result, nil
}

func validateName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsAny(name, "\r\n\x00") {
		return "", errors.New("invalid name")
	}
	return name, nil
}

func validateLimits(budget *int64, rpm *int, concurrency *int, expiresAt *time.Time, now time.Time) error {
	if budget != nil && *budget < 0 {
		return apperr.WithParam(400, "invalid_budget", "Budget must not be negative.", "monthly_budget_micros")
	}
	if rpm != nil && (*rpm < 1 || *rpm > 600) {
		return apperr.WithParam(400, "invalid_rpm", "RPM must be between 1 and 600.", "rpm_limit")
	}
	if concurrency != nil && (*concurrency < 1 || *concurrency > 100) {
		return apperr.WithParam(400, "invalid_concurrency", "Concurrency must be between 1 and 100.", "concurrency_limit")
	}
	if expiresAt != nil && !expiresAt.After(now) {
		return apperr.WithParam(400, "invalid_expiry", "Expiry must be in the future.", "expires_at")
	}
	return nil
}

func (s *Service) audit(ctx context.Context, userID, action, targetID, summary string) {
	_ = s.store.CreateAuditLog(ctx, &store.AuditLog{
		ID: ids.New("aud_"), ActorUserID: userID, Action: action, TargetType: "access_key",
		TargetID: targetID, Summary: summary, CreatedAt: s.now(),
	})
}

func monthStart(now time.Time) time.Time {
	utc := now.UTC()
	return time.Date(utc.Year(), utc.Month(), 1, 0, 0, 0, 0, time.UTC)
}
