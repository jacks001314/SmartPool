package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/syntropy/model-gateway/internal/accesskeys"
	"github.com/syntropy/model-gateway/internal/auth"
	"github.com/syntropy/model-gateway/internal/config"
	"github.com/syntropy/model-gateway/internal/connections"
	"github.com/syntropy/model-gateway/internal/credentials"
	"github.com/syntropy/model-gateway/internal/gateway"
	"github.com/syntropy/model-gateway/internal/ids"
	"github.com/syntropy/model-gateway/internal/migrate"
	"github.com/syntropy/model-gateway/internal/notifications"
	"github.com/syntropy/model-gateway/internal/providerengine/bifrostengine"
	"github.com/syntropy/model-gateway/internal/quota"
	"github.com/syntropy/model-gateway/internal/secure"
	"github.com/syntropy/model-gateway/internal/store"
	"github.com/syntropy/model-gateway/internal/store/postgres"
)

type Runtime struct {
	Config      config.Config
	Store       store.Store
	Redis       *redis.Client
	Engine      *bifrostengine.Engine
	Limiter     *quota.Redis
	Auth        *auth.Service
	Connections *connections.Service
	AccessKeys  *accesskeys.Service
	Gateway     *gateway.Service
}

func New(ctx context.Context, cfg config.Config, runMigrations bool) (*Runtime, error) {
	redisOptions, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	redisClient := redis.NewClient(redisOptions)
	if err := redisClient.Ping(ctx).Err(); err != nil {
		_ = redisClient.Close()
		return nil, fmt.Errorf("connect redis: %w", err)
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		_ = redisClient.Close()
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if runMigrations {
		if err := migrate.Run(ctx, db.Pool()); err != nil {
			db.Close()
			_ = redisClient.Close()
			return nil, fmt.Errorf("migrate postgres: %w", err)
		}
	}
	keyring, err := secure.ParseKeyring(cfg.CredentialEncryptionKey, cfg.CredentialKeyVersion)
	if err != nil {
		db.Close()
		_ = redisClient.Close()
		return nil, fmt.Errorf("credential key: %w", err)
	}
	credentialService := credentials.New(keyring)
	engine, err := bifrostengine.New(ctx, bifrostengine.Config{
		OpenAIBaseURL: cfg.OpenAIBaseURL, DeepSeekBaseURL: cfg.DeepSeekBaseURL,
		AllowPrivate: cfg.AllowPrivateProviderURLs, Timeout: cfg.UpstreamTimeout,
		StreamIdle: cfg.StreamIdleTimeout,
	})
	if err != nil {
		db.Close()
		_ = redisClient.Close()
		return nil, fmt.Errorf("initialize provider engine: %w", err)
	}
	limiter := quota.NewRedis(redisClient)
	var authOptions []auth.Option
	if cfg.EmailMode == "smtp" {
		sender, senderErr := notifications.NewSMTP(notifications.Config{
			Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword, From: cfg.SMTPFrom, TLSMode: cfg.SMTPTLSMode,
			ConsoleURL: cfg.ConsoleOrigin,
		})
		if senderErr != nil {
			engine.Close()
			db.Close()
			_ = redisClient.Close()
			return nil, fmt.Errorf("initialize SMTP email: %w", senderErr)
		}
		authOptions = append(authOptions, auth.WithEmailDelivery(sender))
	}
	authService, err := auth.NewService(db, cfg.SessionSecret, cfg.SessionTTL, limiter, cfg.ExposeDevEmailTokens, authOptions...)
	if err != nil {
		engine.Close()
		db.Close()
		_ = redisClient.Close()
		return nil, err
	}
	connectionService, err := connections.New(db, credentialService, engine, cfg.AllowPrivateProviderURLs)
	if err != nil {
		engine.Close()
		db.Close()
		_ = redisClient.Close()
		return nil, err
	}
	keyService := accesskeys.New(db, cfg.AccessKeyHMACSecret)
	gatewayService := gateway.New(db, engine, limiter, credentialService, cfg.AccessKeyHMACSecret)
	return &Runtime{
		Config: cfg, Store: db, Redis: redisClient, Engine: engine, Limiter: limiter,
		Auth: authService, Connections: connectionService, AccessKeys: keyService, Gateway: gatewayService,
	}, nil
}

func (r *Runtime) Close() {
	if r == nil {
		return
	}
	if r.Engine != nil {
		r.Engine.Close()
	}
	if r.Store != nil {
		r.Store.Close()
	}
	if r.Redis != nil {
		_ = r.Redis.Close()
	}
}

func (r *Runtime) RedisPing(ctx context.Context) error {
	if r.Redis == nil {
		return errors.New("redis is not configured")
	}
	return r.Redis.Ping(ctx).Err()
}

func EnsureAdmin(ctx context.Context, st store.Store, cfg config.Config) (bool, error) {
	email := strings.TrimSpace(cfg.AdminEmail)
	if email == "" || cfg.AdminPassword == "" {
		return false, nil
	}
	normalized, err := auth.NormalizeEmail(email)
	if err != nil {
		return false, fmt.Errorf("ADMIN_EMAIL: %w", err)
	}
	if err := auth.ValidatePassword(cfg.AdminPassword); err != nil {
		return false, fmt.Errorf("ADMIN_PASSWORD: %w", err)
	}
	if _, err := st.GetUserByEmail(ctx, normalized); err == nil {
		return false, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return false, err
	}
	hash, err := secure.HashPassword(cfg.AdminPassword)
	if err != nil {
		return false, err
	}
	now := time.Now().UTC()
	user := &store.User{
		ID: ids.New("usr_"), Email: normalized, DisplayName: "Platform Admin", PasswordHash: hash,
		EmailVerifiedAt: &now, Status: store.UserActive, IsPlatformAdmin: true, CreatedAt: now, UpdatedAt: now,
	}
	tenant := &store.Tenant{
		ID: ids.New("ten_"), Kind: "personal", Name: "Platform Admin", Status: store.TenantActive,
		CreatedAt: now, UpdatedAt: now,
	}
	member := &store.TenantMember{TenantID: tenant.ID, UserID: user.ID, Role: "owner", CreatedAt: now}
	if err := st.CreateUser(ctx, user, tenant, member); err != nil {
		return false, err
	}
	return true, nil
}
