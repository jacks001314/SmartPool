package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/syntropy/model-gateway/internal/store"
)

type Store struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	if cfg.MaxConns < 10 {
		cfg.MaxConns = 10
	}
	if cfg.MinConns < 1 {
		cfg.MinConns = 1
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET TIME ZONE 'UTC'")
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Pool() *pgxpool.Pool            { return s.pool }
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }
func (s *Store) Close()                         { s.pool.Close() }

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return store.ErrConflict
	}
	return err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (*store.User, error) {
	var user store.User
	err := row.Scan(
		&user.ID, &user.Email, &user.DisplayName, &user.PasswordHash,
		&user.EmailVerifiedAt, &user.Status, &user.IsPlatformAdmin,
		&user.ExternalAccessKeysEnabled, &user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &user, nil
}

func (s *Store) CreateUser(ctx context.Context, user *store.User, tenant *store.Tenant, member *store.TenantMember) error {
	return s.createUser(ctx, user, tenant, member, nil)
}

func (s *Store) CreateExternalUser(ctx context.Context, identity *store.ExternalIdentity, user *store.User, tenant *store.Tenant, member *store.TenantMember) error {
	if identity == nil || identity.UserID != user.ID {
		return store.ErrConflict
	}
	return s.createUser(ctx, user, tenant, member, identity)
}

func (s *Store) createUser(ctx context.Context, user *store.User, tenant *store.Tenant, member *store.TenantMember, identity *store.ExternalIdentity) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `INSERT INTO users
		(id, email, display_name, password_hash, email_verified_at, status, is_platform_admin, external_access_keys_enabled, last_login_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		user.ID, user.Email, user.DisplayName, user.PasswordHash, user.EmailVerifiedAt, user.Status, user.IsPlatformAdmin, user.ExternalAccessKeysEnabled, user.LastLoginAt, user.CreatedAt, user.UpdatedAt)
	if err != nil {
		return mapErr(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO tenants (id, kind, name, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6)`, tenant.ID, tenant.Kind, tenant.Name, tenant.Status, tenant.CreatedAt, tenant.UpdatedAt)
	if err != nil {
		return mapErr(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO tenant_members (tenant_id, user_id, role, created_at)
		VALUES ($1,$2,$3,$4)`, member.TenantID, member.UserID, member.Role, member.CreatedAt)
	if err != nil {
		return mapErr(err)
	}
	if identity != nil {
		if _, err := tx.Exec(ctx, `INSERT INTO external_identities
			(provider, subject, user_id, email, login, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			identity.Provider, identity.Subject, identity.UserID, identity.Email, identity.Login, identity.CreatedAt, identity.UpdatedAt); err != nil {
			return mapErr(err)
		}
	}
	return tx.Commit(ctx)
}

func scanExternalIdentity(row rowScanner) (*store.ExternalIdentity, error) {
	var identity store.ExternalIdentity
	err := row.Scan(&identity.Provider, &identity.Subject, &identity.UserID, &identity.Email, &identity.Login, &identity.CreatedAt, &identity.UpdatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	return &identity, nil
}

func (s *Store) GetExternalIdentity(ctx context.Context, provider, subject string) (*store.ExternalIdentity, error) {
	return scanExternalIdentity(s.pool.QueryRow(ctx, `SELECT provider, subject, user_id, email, login, created_at, updated_at
		FROM external_identities WHERE provider=$1 AND subject=$2`, provider, subject))
}

func (s *Store) CreateExternalIdentity(ctx context.Context, identity *store.ExternalIdentity) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO external_identities
		(provider, subject, user_id, email, login, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		identity.Provider, identity.Subject, identity.UserID, identity.Email, identity.Login, identity.CreatedAt, identity.UpdatedAt)
	return mapErr(err)
}

func (s *Store) UpdateExternalIdentity(ctx context.Context, identity *store.ExternalIdentity) error {
	tag, err := s.pool.Exec(ctx, `UPDATE external_identities SET email=$3, login=$4, updated_at=$5
		WHERE provider=$1 AND subject=$2`, identity.Provider, identity.Subject, identity.Email, identity.Login, identity.UpdatedAt)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}
func (s *Store) GetUserByEmail(ctx context.Context, email string) (*store.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT id, email, display_name, password_hash, email_verified_at, status, is_platform_admin, external_access_keys_enabled, last_login_at, created_at, updated_at FROM users WHERE email=$1`, email))
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*store.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT id, email, display_name, password_hash, email_verified_at, status, is_platform_admin, external_access_keys_enabled, last_login_at, created_at, updated_at FROM users WHERE id=$1`, id))
}

func (s *Store) GetPersonalTenant(ctx context.Context, userID string) (*store.Tenant, error) {
	var tenant store.Tenant
	err := s.pool.QueryRow(ctx, `SELECT t.id, t.kind, t.name, t.status, t.created_at, t.updated_at
		FROM tenant_members m JOIN tenants t ON t.id=m.tenant_id
		WHERE m.user_id=$1
		ORDER BY CASE WHEN t.kind='personal' THEN 0 ELSE 1 END, m.created_at LIMIT 1`, userID).
		Scan(&tenant.ID, &tenant.Kind, &tenant.Name, &tenant.Status, &tenant.CreatedAt, &tenant.UpdatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	return &tenant, nil
}

func (s *Store) UpdateLastLogin(ctx context.Context, userID string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET last_login_at=$2, updated_at=$2 WHERE id=$1`, userID, at)
	return mapErr(err)
}

func (s *Store) MarkEmailVerified(ctx context.Context, userID string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET email_verified_at=COALESCE(email_verified_at,$2), status=CASE WHEN status='pending' THEN 'active' ELSE status END, updated_at=$2 WHERE id=$1`, userID, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) UpdateUserProfile(ctx context.Context, userID, displayName string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET display_name=$2, updated_at=$3 WHERE id=$1`, userID, displayName, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) UpdateUserPassword(ctx context.Context, userID, passwordHash string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET password_hash=$2, updated_at=$3 WHERE id=$1`, userID, passwordHash, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) SetUserStatus(ctx context.Context, userID, status string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET status=$2, updated_at=$3 WHERE id=$1`, userID, status, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) SetUserPlatformAdmin(ctx context.Context, userID string, enabled bool, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET is_platform_admin=$2, updated_at=$3 WHERE id=$1`, userID, enabled, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) SetUserExternalAccessKeys(ctx context.Context, userID string, enabled bool, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET external_access_keys_enabled=$2, updated_at=$3 WHERE id=$1`, userID, enabled, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) ListUsers(ctx context.Context, query string, limit int) ([]store.User, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `SELECT id, email, display_name, password_hash, email_verified_at, status, is_platform_admin, external_access_keys_enabled, last_login_at, created_at, updated_at
		FROM users
		WHERE ($1='' OR email ILIKE '%'||$1||'%' OR display_name ILIKE '%'||$1||'%')
		ORDER BY created_at DESC LIMIT $2`, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []store.User
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		user.PasswordHash = ""
		users = append(users, *user)
	}
	return users, rows.Err()
}

func (s *Store) CreateOneTimeToken(ctx context.Context, token *store.OneTimeToken) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE one_time_tokens SET used_at=$3
		WHERE user_id=$1 AND purpose=$2 AND used_at IS NULL`, token.UserID, token.Purpose, token.CreatedAt); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO one_time_tokens (id, user_id, purpose, token_hash, expires_at, used_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		token.ID, token.UserID, token.Purpose, token.TokenHash, token.ExpiresAt, token.UsedAt, token.CreatedAt)
	if err != nil {
		return mapErr(err)
	}
	return tx.Commit(ctx)
}

func (s *Store) ConsumeOneTimeToken(ctx context.Context, tokenHash []byte, purpose string, now time.Time) (string, error) {
	var userID string
	err := s.pool.QueryRow(ctx, `UPDATE one_time_tokens SET used_at=$3
		WHERE token_hash=$1 AND purpose=$2 AND used_at IS NULL AND expires_at > $3
		RETURNING user_id`, tokenHash, purpose, now).Scan(&userID)
	if err != nil {
		return "", mapErr(err)
	}
	return userID, nil
}

func (s *Store) CreateSession(ctx context.Context, session *store.Session) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO login_sessions
		(id, user_id, token_hash, ip_hash, user_agent, expires_at, revoked_at, last_seen_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		session.ID, session.UserID, session.TokenHash, session.IPHash, session.UserAgent,
		session.ExpiresAt, session.RevokedAt, session.LastSeenAt, session.CreatedAt)
	return mapErr(err)
}

func (s *Store) GetSession(ctx context.Context, tokenHash []byte, now time.Time) (*store.SessionContext, error) {
	row := s.pool.QueryRow(ctx, `SELECT
			s.id, s.user_id, s.token_hash, s.ip_hash, s.user_agent, s.expires_at, s.revoked_at, s.last_seen_at, s.created_at,
			u.id, u.email, u.display_name, u.password_hash, u.email_verified_at, u.status, u.is_platform_admin, u.external_access_keys_enabled, u.last_login_at, u.created_at, u.updated_at,
			t.id, t.kind, t.name, t.status, t.created_at, t.updated_at
		FROM login_sessions s
		JOIN users u ON u.id=s.user_id
		JOIN tenant_members m ON m.user_id=u.id
		JOIN tenants t ON t.id=m.tenant_id
		WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at > $2
		ORDER BY CASE WHEN t.kind='personal' THEN 0 ELSE 1 END, m.created_at LIMIT 1`, tokenHash, now)
	var sc store.SessionContext
	err := row.Scan(
		&sc.Session.ID, &sc.Session.UserID, &sc.Session.TokenHash, &sc.Session.IPHash, &sc.Session.UserAgent,
		&sc.Session.ExpiresAt, &sc.Session.RevokedAt, &sc.Session.LastSeenAt, &sc.Session.CreatedAt,
		&sc.User.ID, &sc.User.Email, &sc.User.DisplayName, &sc.User.PasswordHash, &sc.User.EmailVerifiedAt,
		&sc.User.Status, &sc.User.IsPlatformAdmin, &sc.User.ExternalAccessKeysEnabled, &sc.User.LastLoginAt, &sc.User.CreatedAt, &sc.User.UpdatedAt,
		&sc.Tenant.ID, &sc.Tenant.Kind, &sc.Tenant.Name, &sc.Tenant.Status, &sc.Tenant.CreatedAt, &sc.Tenant.UpdatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	sc.User.PasswordHash = ""
	sc.Session.TokenHash = nil
	return &sc, nil
}

func (s *Store) TouchSession(ctx context.Context, sessionID string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE login_sessions SET last_seen_at=$2 WHERE id=$1`, sessionID, at)
	return mapErr(err)
}

func (s *Store) RevokeSession(ctx context.Context, sessionID string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE login_sessions SET revoked_at=$2 WHERE id=$1 AND revoked_at IS NULL`, sessionID, at)
	return mapErr(err)
}

func (s *Store) RevokeOtherSessions(ctx context.Context, userID, keepSessionID string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE login_sessions SET revoked_at=$3
		WHERE user_id=$1 AND revoked_at IS NULL AND ($2='' OR id <> $2)`, userID, keepSessionID, at)
	return mapErr(err)
}

func (s *Store) ListSessions(ctx context.Context, userID string) ([]store.Session, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, user_id, token_hash, ip_hash, user_agent, expires_at, revoked_at, last_seen_at, created_at
		FROM login_sessions WHERE user_id=$1 AND revoked_at IS NULL ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []store.Session
	for rows.Next() {
		var session store.Session
		if err := rows.Scan(&session.ID, &session.UserID, &session.TokenHash, &session.IPHash, &session.UserAgent,
			&session.ExpiresAt, &session.RevokedAt, &session.LastSeenAt, &session.CreatedAt); err != nil {
			return nil, err
		}
		session.TokenHash = nil
		session.IPHash = nil
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func nullableInt64(value int64) *int64 {
	if value == 0 {
		return nil
	}
	return &value
}

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
