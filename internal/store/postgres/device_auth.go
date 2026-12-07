package postgres

import (
	"context"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
)

const deviceAuthorizationColumns = `id, client_id, client_version, device_name, redirect_uri, state,
	code_challenge, code_challenge_method, scope, status, user_id, tenant_id, code_hash, code_expires_at,
	expires_at, approved_at, consumed_at, created_at, updated_at`

func scanDeviceAuthorization(row rowScanner) (*store.DeviceAuthorization, error) {
	var item store.DeviceAuthorization
	var userID, tenantID *string
	err := row.Scan(
		&item.ID, &item.ClientID, &item.ClientVersion, &item.DeviceName, &item.RedirectURI, &item.State,
		&item.CodeChallenge, &item.CodeChallengeMethod, &item.Scope, &item.Status, &userID, &tenantID,
		&item.CodeHash, &item.CodeExpiresAt, &item.ExpiresAt, &item.ApprovedAt, &item.ConsumedAt,
		&item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	if userID != nil {
		item.UserID = *userID
	}
	if tenantID != nil {
		item.TenantID = *tenantID
	}
	item.CodeHash = append([]byte(nil), item.CodeHash...)
	return &item, nil
}

func (s *Store) CreateDeviceAuthorization(ctx context.Context, item *store.DeviceAuthorization) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO device_authorizations
		(id, client_id, client_version, device_name, redirect_uri, state, code_challenge, code_challenge_method,
		 scope, status, user_id, tenant_id, code_hash, code_expires_at, expires_at, approved_at, consumed_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
		item.ID, item.ClientID, item.ClientVersion, item.DeviceName, item.RedirectURI, item.State,
		item.CodeChallenge, item.CodeChallengeMethod, item.Scope, item.Status, nullableString(item.UserID),
		nullableString(item.TenantID), item.CodeHash, item.CodeExpiresAt, item.ExpiresAt, item.ApprovedAt,
		item.ConsumedAt, item.CreatedAt, item.UpdatedAt)
	return mapErr(err)
}

func (s *Store) GetDeviceAuthorization(ctx context.Context, id string) (*store.DeviceAuthorization, error) {
	return scanDeviceAuthorization(s.pool.QueryRow(ctx, `SELECT `+deviceAuthorizationColumns+`
		FROM device_authorizations WHERE id=$1`, id))
}

func (s *Store) ApproveDeviceAuthorization(ctx context.Context, id, userID, tenantID string, codeHash []byte,
	codeExpiresAt, at time.Time,
) error {
	tag, err := s.pool.Exec(ctx, `UPDATE device_authorizations
		SET status='approved', user_id=$2, tenant_id=$3, code_hash=$4, code_expires_at=$5,
			approved_at=$6, updated_at=$6
		WHERE id=$1 AND status='pending' AND expires_at>$6`,
		id, userID, tenantID, codeHash, codeExpiresAt, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) DenyDeviceAuthorization(ctx context.Context, id, status string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE device_authorizations
		SET status=$2, updated_at=$3 WHERE id=$1 AND status IN ('pending','approved')`, id, status, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) ConsumeDeviceAuthorization(ctx context.Context, id string, codeHash []byte, at time.Time) (*store.DeviceAuthorization, error) {
	return scanDeviceAuthorization(s.pool.QueryRow(ctx, `UPDATE device_authorizations
		SET status='consumed', consumed_at=$3, updated_at=$3
		WHERE id=$1 AND status='approved' AND code_hash=$2 AND code_expires_at>$3
		RETURNING `+deviceAuthorizationColumns, id, codeHash, at))
}

const desktopGrantColumns = `id, device_authorization_id, user_id, tenant_id, client_id, device_name,
	access_key_id, refresh_token_hash, refresh_expires_at, last_used_at, revoked_at, created_at, updated_at`

func scanDesktopGrant(row rowScanner) (*store.DesktopGrant, error) {
	var item store.DesktopGrant
	err := row.Scan(
		&item.ID, &item.DeviceAuthorizationID, &item.UserID, &item.TenantID, &item.ClientID,
		&item.DeviceName, &item.AccessKeyID, &item.RefreshTokenHash, &item.RefreshExpiresAt,
		&item.LastUsedAt, &item.RevokedAt, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	item.RefreshTokenHash = append([]byte(nil), item.RefreshTokenHash...)
	return &item, nil
}

func (s *Store) CreateDesktopGrant(ctx context.Context, item *store.DesktopGrant) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO desktop_grants
		(id, device_authorization_id, user_id, tenant_id, client_id, device_name, access_key_id,
		 refresh_token_hash, refresh_expires_at, last_used_at, revoked_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		item.ID, item.DeviceAuthorizationID, item.UserID, item.TenantID, item.ClientID, item.DeviceName,
		item.AccessKeyID, item.RefreshTokenHash, item.RefreshExpiresAt, item.LastUsedAt, item.RevokedAt,
		item.CreatedAt, item.UpdatedAt)
	return mapErr(err)
}

func (s *Store) GetDesktopGrantByRefreshHash(ctx context.Context, hash []byte) (*store.DesktopGrant, error) {
	return scanDesktopGrant(s.pool.QueryRow(ctx, `SELECT `+desktopGrantColumns+`
		FROM desktop_grants WHERE refresh_token_hash=$1`, hash))
}

func (s *Store) RotateDesktopGrant(ctx context.Context, grantID string, oldRefreshHash []byte,
	newAccessKeyID string, newRefreshHash []byte, refreshExpiresAt, at time.Time,
) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var oldAccessKeyID string
	err = tx.QueryRow(ctx, `SELECT access_key_id FROM desktop_grants
		WHERE id=$1 AND refresh_token_hash=$2 AND revoked_at IS NULL AND refresh_expires_at>$3 FOR UPDATE`,
		grantID, oldRefreshHash, at).Scan(&oldAccessKeyID)
	if err != nil {
		return mapErr(err)
	}
	tag, err := tx.Exec(ctx, `UPDATE desktop_grants
		SET access_key_id=$3, refresh_token_hash=$4, refresh_expires_at=$5, last_used_at=$6, updated_at=$6
		WHERE id=$1 AND refresh_token_hash=$2 AND revoked_at IS NULL AND refresh_expires_at>$6`,
		grantID, oldRefreshHash, newAccessKeyID, newRefreshHash, refreshExpiresAt, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE access_keys SET revoked_at=COALESCE(revoked_at,$2), updated_at=$2
		WHERE id=$1`, oldAccessKeyID, at); err != nil {
		return mapErr(err)
	}
	return tx.Commit(ctx)
}

func (s *Store) RevokeDesktopGrant(ctx context.Context, grantID string, at time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var accessKeyID string
	err = tx.QueryRow(ctx, `SELECT access_key_id FROM desktop_grants WHERE id=$1 FOR UPDATE`, grantID).Scan(&accessKeyID)
	if err != nil {
		return mapErr(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE desktop_grants
		SET revoked_at=COALESCE(revoked_at,$2), updated_at=$2 WHERE id=$1`, grantID, at); err != nil {
		return mapErr(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE access_keys SET revoked_at=COALESCE(revoked_at,$2), updated_at=$2
		WHERE id=$1`, accessKeyID, at); err != nil {
		return mapErr(err)
	}
	return tx.Commit(ctx)
}

func (s *Store) ListDesktopGrants(ctx context.Context, userID string) ([]store.DesktopGrant, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+desktopGrantColumns+`
		FROM desktop_grants WHERE user_id=$1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []store.DesktopGrant
	for rows.Next() {
		item, err := scanDesktopGrant(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}
