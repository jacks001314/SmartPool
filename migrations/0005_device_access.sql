CREATE TABLE IF NOT EXISTS device_authorizations (
    id text PRIMARY KEY,
    client_id text NOT NULL,
    client_version text NOT NULL DEFAULT '',
    device_name text NOT NULL,
    redirect_uri text NOT NULL,
    state text NOT NULL,
    code_challenge text NOT NULL,
    code_challenge_method text NOT NULL CHECK (code_challenge_method = 'S256'),
    scope text NOT NULL,
    status text NOT NULL CHECK (status IN ('pending','approved','denied','consumed','expired','failed')),
    user_id text REFERENCES users(id) ON DELETE CASCADE,
    tenant_id text REFERENCES tenants(id) ON DELETE CASCADE,
    code_hash bytea UNIQUE,
    code_expires_at timestamptz,
    expires_at timestamptz NOT NULL,
    approved_at timestamptz,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS device_authorizations_expiry_idx
    ON device_authorizations(status, expires_at);
CREATE INDEX IF NOT EXISTS device_authorizations_user_idx
    ON device_authorizations(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS desktop_grants (
    id text PRIMARY KEY,
    device_authorization_id text NOT NULL UNIQUE REFERENCES device_authorizations(id) ON DELETE CASCADE,
    user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tenant_id text NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    client_id text NOT NULL,
    device_name text NOT NULL,
    access_key_id text NOT NULL REFERENCES access_keys(id) ON DELETE CASCADE,
    refresh_token_hash bytea NOT NULL UNIQUE,
    refresh_expires_at timestamptz NOT NULL,
    last_used_at timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS desktop_grants_user_idx
    ON desktop_grants(user_id, created_at DESC);

ALTER TABLE access_keys
    ADD COLUMN IF NOT EXISTS credential_source text NOT NULL DEFAULT 'owned';
ALTER TABLE access_keys
    DROP CONSTRAINT IF EXISTS access_keys_credential_source_check;
ALTER TABLE access_keys
    ADD CONSTRAINT access_keys_credential_source_check
    CHECK (credential_source IN ('owned','platform'));

ALTER TABLE provider_connections
    ADD COLUMN IF NOT EXISTS scope text NOT NULL DEFAULT 'user';
ALTER TABLE provider_connections
    DROP CONSTRAINT IF EXISTS provider_connections_scope_check;
ALTER TABLE provider_connections
    ADD CONSTRAINT provider_connections_scope_check
    CHECK (scope IN ('user','platform'));
CREATE INDEX IF NOT EXISTS provider_connections_scope_idx
    ON provider_connections(scope, provider, status) WHERE status <> 'deleted';
