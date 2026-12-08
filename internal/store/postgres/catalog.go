package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
)

func scanConnection(row rowScanner) (*store.ProviderConnection, error) {
	var connection store.ProviderConnection
	var lastError *string
	err := row.Scan(
		&connection.ID, &connection.TenantID, &connection.UserID, &connection.Scope, &connection.Provider, &connection.Label,
		&connection.AuthKind, &connection.BaseURL, &connection.EncryptedSecret, &connection.SecretNonce,
		&connection.EncryptionKeyVersion, &connection.SecretPrefix, &connection.SecretLast4,
		&connection.Status, &connection.Enabled, &connection.RoutingPriority, &connection.RoutingWeight,
		&connection.LastVerifiedAt, &lastError, &connection.CreatedAt, &connection.UpdatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	if lastError != nil {
		connection.LastErrorClass = *lastError
	}
	return &connection, nil
}

const connectionColumns = `id, tenant_id, user_id, scope, provider, label, auth_kind, base_url, encrypted_secret, secret_nonce,
	encryption_key_version, secret_prefix, secret_last4, status, enabled, routing_priority, routing_weight,
	last_verified_at, last_error_class, created_at, updated_at`

func (s *Store) ListConnections(ctx context.Context, tenantID string) ([]store.ProviderConnection, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+connectionColumns+` FROM provider_connections
		WHERE tenant_id=$1 AND scope='user' AND status <> 'deleted' ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var connections []store.ProviderConnection
	for rows.Next() {
		connection, err := scanConnection(rows)
		if err != nil {
			return nil, err
		}
		connections = append(connections, *connection)
	}
	return connections, rows.Err()
}

func (s *Store) ListPlatformConnections(ctx context.Context) ([]store.ProviderConnection, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+connectionColumns+` FROM provider_connections
		WHERE scope='platform' AND status <> 'deleted' ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var connections []store.ProviderConnection
	for rows.Next() {
		connection, err := scanConnection(rows)
		if err != nil {
			return nil, err
		}
		connections = append(connections, *connection)
	}
	return connections, rows.Err()
}

func (s *Store) GetConnection(ctx context.Context, tenantID, id string) (*store.ProviderConnection, error) {
	return scanConnection(s.pool.QueryRow(ctx, `SELECT `+connectionColumns+` FROM provider_connections
		WHERE id=$1 AND tenant_id=$2 AND status <> 'deleted'`, id, tenantID))
}

func (s *Store) CreateConnection(ctx context.Context, connection *store.ProviderConnection) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO provider_connections
		(id, tenant_id, user_id, scope, provider, label, auth_kind, base_url, encrypted_secret, secret_nonce,
		 encryption_key_version, secret_prefix, secret_last4, status, enabled, routing_priority, routing_weight,
		 last_verified_at, last_error_class, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`,
		connection.ID, connection.TenantID, connection.UserID, connection.Scope, connection.Provider, connection.Label,
		connection.AuthKind, connection.BaseURL, connection.EncryptedSecret, connection.SecretNonce,
		connection.EncryptionKeyVersion, connection.SecretPrefix, connection.SecretLast4, connection.Status,
		connection.Enabled, connection.RoutingPriority, connection.RoutingWeight, connection.LastVerifiedAt,
		nullableString(connection.LastErrorClass), connection.CreatedAt, connection.UpdatedAt)
	return mapErr(err)
}

func (s *Store) UpdateConnection(ctx context.Context, tenantID, id string, update store.ConnectionUpdate, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE provider_connections SET label=$3, base_url=$4, enabled=$5, updated_at=$6
		WHERE id=$1 AND tenant_id=$2 AND status <> 'deleted'`, id, tenantID, update.Label, update.BaseURL, update.Enabled, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) SetConnectionStatus(ctx context.Context, tenantID, id, status string, enabled bool, verifiedAt *time.Time, errorClass string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE provider_connections
		SET status=$3, enabled=$4, last_verified_at=$5, last_error_class=$6, updated_at=$7
		WHERE id=$1 AND tenant_id=$2 AND status <> 'deleted'`,
		id, tenantID, status, enabled, verifiedAt, nullableString(errorClass), at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) RotateConnectionSecret(ctx context.Context, tenantID, id string, ciphertext, nonce []byte, version int, prefix, last4 string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE provider_connections
		SET encrypted_secret=$3, secret_nonce=$4, encryption_key_version=$5, secret_prefix=$6, secret_last4=$7,
		status='active', enabled=true, last_verified_at=$8, last_error_class=NULL, updated_at=$8
		WHERE id=$1 AND tenant_id=$2 AND status <> 'deleted'`,
		id, tenantID, ciphertext, nonce, version, prefix, last4, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteConnection(ctx context.Context, tenantID, id string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE provider_connections
		SET status='deleted', enabled=false, encrypted_secret=''::bytea, secret_nonce=''::bytea, updated_at=$3
		WHERE id=$1 AND tenant_id=$2 AND status <> 'deleted'`, id, tenantID, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) ListActiveConnectionsForModel(ctx context.Context, tenantID, provider, upstreamModelID string) ([]store.ProviderConnection, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+connectionColumns+` FROM provider_connections pc
		WHERE pc.enabled=true AND pc.status='active' AND pc.provider=$2
		AND (($1='' AND pc.scope='platform') OR ($1<>'' AND pc.tenant_id=$1 AND pc.scope='user'))
		AND (
			EXISTS (SELECT 1 FROM connection_models cm WHERE cm.connection_id=pc.id AND cm.upstream_model_id=$3)
			OR NOT EXISTS (SELECT 1 FROM connection_models cm WHERE cm.connection_id=pc.id)
		)
		ORDER BY CASE WHEN EXISTS (
			SELECT 1 FROM connection_models cm WHERE cm.connection_id=pc.id AND cm.upstream_model_id=$3
		) THEN 0 ELSE 1 END, pc.routing_priority DESC, pc.created_at DESC`, tenantID, provider, upstreamModelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var connections []store.ProviderConnection
	for rows.Next() {
		connection, err := scanConnection(rows)
		if err != nil {
			return nil, err
		}
		connections = append(connections, *connection)
	}
	return connections, rows.Err()
}

func (s *Store) FindActiveConnectionForModel(ctx context.Context, tenantID, provider, upstreamModelID string) (*store.ProviderConnection, error) {
	return scanConnection(s.pool.QueryRow(ctx, `SELECT `+connectionColumns+` FROM provider_connections pc
		WHERE pc.tenant_id=$1 AND pc.provider=$2 AND pc.enabled=true AND pc.status='active'
		AND (
			EXISTS (SELECT 1 FROM connection_models cm WHERE cm.connection_id=pc.id AND cm.upstream_model_id=$3)
			OR NOT EXISTS (SELECT 1 FROM connection_models cm WHERE cm.connection_id=pc.id)
		)
		ORDER BY CASE WHEN EXISTS (
			SELECT 1 FROM connection_models cm WHERE cm.connection_id=pc.id AND cm.upstream_model_id=$3
		) THEN 0 ELSE 1 END, pc.created_at DESC LIMIT 1`, tenantID, provider, upstreamModelID))
}

func (s *Store) UpdateConnectionRouting(ctx context.Context, id string, priority, weight int, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE provider_connections
		SET routing_priority=$2, routing_weight=$3, updated_at=$4
		WHERE id=$1 AND scope='platform' AND status <> 'deleted'`, id, priority, weight, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) FindActivePlatformConnectionForModel(ctx context.Context, provider, upstreamModelID string) (*store.ProviderConnection, error) {
	return scanConnection(s.pool.QueryRow(ctx, `SELECT `+connectionColumns+` FROM provider_connections pc
		WHERE pc.scope='platform' AND pc.provider=$1 AND pc.enabled=true AND pc.status='active'
		AND (
			EXISTS (SELECT 1 FROM connection_models cm WHERE cm.connection_id=pc.id AND cm.upstream_model_id=$2)
			OR NOT EXISTS (SELECT 1 FROM connection_models cm WHERE cm.connection_id=pc.id)
		)
		ORDER BY CASE WHEN EXISTS (
			SELECT 1 FROM connection_models cm WHERE cm.connection_id=pc.id AND cm.upstream_model_id=$2
		) THEN 0 ELSE 1 END, pc.created_at DESC LIMIT 1`, provider, upstreamModelID))
}

func (s *Store) ReplaceConnectionModels(ctx context.Context, connectionID string, models []string, at time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM connection_models WHERE connection_id=$1`, connectionID); err != nil {
		return err
	}
	for _, modelID := range models {
		if _, err := tx.Exec(ctx, `INSERT INTO connection_models (connection_id, upstream_model_id, discovered_at)
			VALUES ($1,$2,$3) ON CONFLICT (connection_id, upstream_model_id) DO UPDATE SET discovered_at=EXCLUDED.discovered_at`,
			connectionID, modelID, at); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) ListConnectionModels(ctx context.Context, tenantID string) (map[string][]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT cm.connection_id, cm.upstream_model_id
		FROM connection_models cm
		JOIN provider_connections pc ON pc.id=cm.connection_id
		WHERE pc.tenant_id=$1 AND pc.scope='user' AND pc.status <> 'deleted'
		ORDER BY cm.connection_id, cm.upstream_model_id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string][]string{}
	for rows.Next() {
		var connectionID, modelID string
		if err := rows.Scan(&connectionID, &modelID); err != nil {
			return nil, err
		}
		result[connectionID] = append(result[connectionID], modelID)
	}
	return result, rows.Err()
}

func (s *Store) ListPlatformConnectionModels(ctx context.Context) (map[string][]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT cm.connection_id, cm.upstream_model_id
		FROM connection_models cm
		JOIN provider_connections pc ON pc.id=cm.connection_id
		WHERE pc.scope='platform' AND pc.status <> 'deleted'
		ORDER BY cm.connection_id, cm.upstream_model_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string][]string{}
	for rows.Next() {
		var connectionID, modelID string
		if err := rows.Scan(&connectionID, &modelID); err != nil {
			return nil, err
		}
		result[connectionID] = append(result[connectionID], modelID)
	}
	return result, rows.Err()
}

func scanAccessKey(row rowScanner, extra bool) (*store.AccessKey, error) {
	var key store.AccessKey
	var allowed []byte
	var budget *int64
	var rpm *int
	var concurrency *int
	dest := []any{
		&key.ID, &key.TenantID, &key.UserID, &key.Name, &key.KeyPrefix, &key.KeyHash, &key.SecretLast4,
		&allowed, &key.CredentialSource, &budget, &rpm, &concurrency, &key.ExpiresAt, &key.LastUsedAt, &key.RevokedAt,
		&key.CreatedAt, &key.UpdatedAt,
	}
	if extra {
		dest = append(dest, &key.UsedMicros, &key.RequestsThisMonth)
	}
	if err := row.Scan(dest...); err != nil {
		return nil, mapErr(err)
	}
	key.MonthlyBudgetMicros = budget
	key.RPMLimit = rpm
	key.ConcurrencyLimit = concurrency
	if len(allowed) > 0 {
		_ = json.Unmarshal(allowed, &key.AllowedModels)
	}
	if key.AllowedModels == nil {
		key.AllowedModels = []string{}
	}
	key.KeyHash = append([]byte(nil), key.KeyHash...)
	return &key, nil
}

const accessKeyColumns = `k.id, k.tenant_id, k.user_id, k.name, k.key_prefix, k.key_hash, k.secret_last4,
	k.allowed_models, k.credential_source, k.monthly_budget_micros, k.rpm_limit, k.concurrency_limit, k.expires_at, k.last_used_at, k.revoked_at,
	k.created_at, k.updated_at`

func (s *Store) ListAccessKeys(ctx context.Context, tenantID string, monthStart time.Time) ([]store.AccessKey, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+accessKeyColumns+`,
			COALESCE(u.used_micros,0), COALESCE(u.requests,0)
		FROM access_keys k
		LEFT JOIN (
			SELECT access_key_id, SUM(cost_micros) AS used_micros, COUNT(*) AS requests
			FROM request_events WHERE tenant_id=$1 AND started_at >= $2 GROUP BY access_key_id
		) u ON u.access_key_id=k.id
		WHERE k.tenant_id=$1 AND k.credential_source=$3 ORDER BY k.created_at DESC`, tenantID, monthStart, store.CredentialSourceOwned)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []store.AccessKey
	for rows.Next() {
		key, err := scanAccessKey(rows, true)
		if err != nil {
			return nil, err
		}
		keys = append(keys, *key)
	}
	return keys, rows.Err()
}

func (s *Store) GetAccessKey(ctx context.Context, tenantID, id string, monthStart time.Time) (*store.AccessKey, error) {
	return scanAccessKey(s.pool.QueryRow(ctx, `SELECT `+accessKeyColumns+`,
			COALESCE(u.used_micros,0), COALESCE(u.requests,0)
		FROM access_keys k
		LEFT JOIN (
			SELECT access_key_id, SUM(cost_micros) AS used_micros, COUNT(*) AS requests
			FROM request_events WHERE tenant_id=$1 AND started_at >= $3 GROUP BY access_key_id
		) u ON u.access_key_id=k.id
		WHERE k.id=$2 AND k.tenant_id=$1 AND k.credential_source=$4`, tenantID, id, monthStart, store.CredentialSourceOwned), true)
}

func (s *Store) CreateAccessKey(ctx context.Context, key *store.AccessKey) error {
	allowed, _ := json.Marshal(key.AllowedModels)
	_, err := s.pool.Exec(ctx, `INSERT INTO access_keys
		(id, tenant_id, user_id, name, key_prefix, key_hash, secret_last4, allowed_models, credential_source,
		 monthly_budget_micros, rpm_limit, concurrency_limit, expires_at, last_used_at, revoked_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		key.ID, key.TenantID, key.UserID, key.Name, key.KeyPrefix, key.KeyHash, key.SecretLast4, allowed, key.CredentialSource,
		key.MonthlyBudgetMicros, key.RPMLimit, key.ConcurrencyLimit, key.ExpiresAt, key.LastUsedAt,
		key.RevokedAt, key.CreatedAt, key.UpdatedAt)
	return mapErr(err)
}

func (s *Store) UpdateAccessKey(ctx context.Context, tenantID, id string, update store.AccessKeyUpdate, at time.Time) error {
	allowed, _ := json.Marshal(update.AllowedModels)
	tag, err := s.pool.Exec(ctx, `UPDATE access_keys SET name=$3, allowed_models=$4,
		monthly_budget_micros=$5, rpm_limit=$6, concurrency_limit=$7, expires_at=$8, updated_at=$9
		WHERE id=$1 AND tenant_id=$2 AND revoked_at IS NULL`,
		id, tenantID, update.Name, allowed, update.MonthlyBudgetMicros, update.RPMLimit,
		update.ConcurrencyLimit, update.ExpiresAt, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) RevokeAccessKey(ctx context.Context, tenantID, id string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE access_keys SET revoked_at=COALESCE(revoked_at,$3), updated_at=$3
		WHERE id=$1 AND tenant_id=$2`, id, tenantID, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteAccessKey(ctx context.Context, tenantID, id string, _ time.Time) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM access_keys WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) FindAccessKeyByHash(ctx context.Context, hash []byte) (*store.AccessKeyAuth, error) {
	var auth store.AccessKeyAuth
	var allowed []byte
	var budget *int64
	var rpm *int
	var concurrency *int
	err := s.pool.QueryRow(ctx, `SELECT
			k.id, k.tenant_id, k.user_id, k.name, k.key_prefix, k.key_hash, k.secret_last4,
			k.allowed_models, k.credential_source, k.monthly_budget_micros, k.rpm_limit, k.concurrency_limit, k.expires_at,
			k.last_used_at, k.revoked_at, k.created_at, k.updated_at,
			u.status, u.external_access_keys_enabled, t.status, u.email
		FROM access_keys k
		JOIN users u ON u.id=k.user_id
		JOIN tenants t ON t.id=k.tenant_id
		WHERE k.key_hash=$1`, hash).Scan(
		&auth.Key.ID, &auth.Key.TenantID, &auth.Key.UserID, &auth.Key.Name, &auth.Key.KeyPrefix,
		&auth.Key.KeyHash, &auth.Key.SecretLast4, &allowed, &auth.Key.CredentialSource, &budget, &rpm, &concurrency,
		&auth.Key.ExpiresAt, &auth.Key.LastUsedAt, &auth.Key.RevokedAt, &auth.Key.CreatedAt, &auth.Key.UpdatedAt,
		&auth.UserStatus, &auth.ExternalAccessKeysEnabled, &auth.TenantStatus, &auth.UserEmail,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	if auth.Key.RevokedAt != nil {
		return nil, store.ErrRevoked
	}
	auth.Key.MonthlyBudgetMicros = budget
	auth.Key.RPMLimit = rpm
	auth.Key.ConcurrencyLimit = concurrency
	if len(allowed) > 0 {
		_ = json.Unmarshal(allowed, &auth.Key.AllowedModels)
	}
	if auth.Key.AllowedModels == nil {
		auth.Key.AllowedModels = []string{}
	}
	auth.Key.KeyHash = append([]byte(nil), auth.Key.KeyHash...)
	return &auth, nil
}

func (s *Store) TouchAccessKey(ctx context.Context, id string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE access_keys SET last_used_at=$2 WHERE id=$1`, id, at)
	return mapErr(err)
}

func scanModelRoute(row rowScanner) (*store.ModelRoute, error) {
	var route store.ModelRoute
	var capabilities []byte
	var input, output, cached *int64
	err := row.Scan(
		&route.PublicModelID, &route.Provider, &route.UpstreamModelID, &route.DisplayName, &route.Enabled,
		&capabilities, &route.ContextWindow, &route.PricingVersion, &input, &output, &cached,
		&route.CreatedAt, &route.UpdatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	if len(capabilities) > 0 {
		_ = json.Unmarshal(capabilities, &route.Capabilities)
	}
	if route.Capabilities == nil {
		route.Capabilities = []string{}
	}
	if input != nil {
		route.InputPerMillionMicros = *input
	}
	if output != nil {
		route.OutputPerMillionMicros = *output
	}
	if cached != nil {
		route.CachedInputMicros = *cached
	}
	return &route, nil
}

const modelRouteQuery = `SELECT r.public_model_id, r.provider, r.upstream_model_id, r.display_name, r.enabled,
	r.capabilities_json, r.context_window, r.pricing_version,
	p.input_per_million_micros, p.output_per_million_micros, p.cached_input_per_million_micros,
	r.created_at, r.updated_at
	FROM model_routes r
	LEFT JOIN pricing p ON p.public_model_id=r.public_model_id AND p.version=r.pricing_version AND p.valid_to IS NULL`

func (s *Store) ListModelRoutes(ctx context.Context, includeDisabled bool) ([]store.ModelRoute, error) {
	query := modelRouteQuery
	if !includeDisabled {
		query += ` WHERE r.enabled=true`
	}
	query += ` ORDER BY r.public_model_id`
	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var routes []store.ModelRoute
	for rows.Next() {
		route, err := scanModelRoute(rows)
		if err != nil {
			return nil, err
		}
		routes = append(routes, *route)
	}
	return routes, rows.Err()
}

func (s *Store) GetModelRoute(ctx context.Context, id string) (*store.ModelRoute, error) {
	return scanModelRoute(s.pool.QueryRow(ctx, modelRouteQuery+` WHERE r.public_model_id=$1`, id))
}

func (s *Store) UpsertModelRoute(ctx context.Context, route *store.ModelRoute, at time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	capabilities, _ := json.Marshal(route.Capabilities)
	if _, err := tx.Exec(ctx, `INSERT INTO model_routes
		(public_model_id, provider, upstream_model_id, display_name, enabled, capabilities_json, context_window,
		 pricing_version, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (public_model_id) DO UPDATE SET
			provider=EXCLUDED.provider, upstream_model_id=EXCLUDED.upstream_model_id,
			display_name=EXCLUDED.display_name, enabled=EXCLUDED.enabled,
			capabilities_json=EXCLUDED.capabilities_json, context_window=EXCLUDED.context_window,
			pricing_version=EXCLUDED.pricing_version, updated_at=EXCLUDED.updated_at`,
		route.PublicModelID, route.Provider, route.UpstreamModelID, route.DisplayName, route.Enabled,
		capabilities, route.ContextWindow, route.PricingVersion, route.CreatedAt, at); err != nil {
		return mapErr(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pricing
		(version, public_model_id, input_per_million_micros, output_per_million_micros,
		 cached_input_per_million_micros, valid_from)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (version, public_model_id) DO UPDATE SET
			input_per_million_micros=EXCLUDED.input_per_million_micros,
			output_per_million_micros=EXCLUDED.output_per_million_micros,
			cached_input_per_million_micros=EXCLUDED.cached_input_per_million_micros,
			valid_from=EXCLUDED.valid_from, valid_to=NULL`,
		route.PricingVersion, route.PublicModelID, route.InputPerMillionMicros,
		route.OutputPerMillionMicros, route.CachedInputMicros, at); err != nil {
		return mapErr(err)
	}
	return tx.Commit(ctx)
}

func (s *Store) SetModelEnabled(ctx context.Context, id string, enabled bool, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE model_routes SET enabled=$2, updated_at=$3 WHERE public_model_id=$1`, id, enabled, at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}
