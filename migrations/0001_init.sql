CREATE TABLE IF NOT EXISTS users (
    id text PRIMARY KEY,
    email text NOT NULL UNIQUE,
    display_name text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 100),
    password_hash text NOT NULL,
    email_verified_at timestamptz,
    status text NOT NULL CHECK (status IN ('pending','active','suspended','deleted')),
    is_platform_admin boolean NOT NULL DEFAULT false,
    last_login_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS tenants (
    id text PRIMARY KEY,
    kind text NOT NULL CHECK (kind IN ('personal','team')),
    name text NOT NULL,
    status text NOT NULL CHECK (status IN ('active','suspended','deleted')),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS tenant_members (
    tenant_id text NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('owner','admin','member')),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, user_id)
);

CREATE TABLE IF NOT EXISTS login_sessions (
    id text PRIMARY KEY,
    user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    ip_hash bytea,
    user_agent text,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    last_seen_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS login_sessions_user_idx ON login_sessions(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS one_time_tokens (
    id text PRIMARY KEY,
    user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose text NOT NULL,
    token_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    created_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS one_time_tokens_user_purpose_idx ON one_time_tokens(user_id, purpose) WHERE used_at IS NULL;

CREATE TABLE IF NOT EXISTS provider_connections (
    id text PRIMARY KEY,
    tenant_id text NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider text NOT NULL CHECK (provider IN ('openai','deepseek')),
    label text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 100),
    auth_kind text NOT NULL DEFAULT 'api_key',
    base_url text NOT NULL,
    encrypted_secret bytea NOT NULL,
    secret_nonce bytea NOT NULL,
    encryption_key_version integer NOT NULL,
    secret_prefix text NOT NULL,
    secret_last4 text NOT NULL,
    status text NOT NULL CHECK (status IN ('verifying','active','needs_attention','disabled','deleted')),
    enabled boolean NOT NULL DEFAULT true,
    last_verified_at timestamptz,
    last_error_class text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS provider_connections_one_active_idx
    ON provider_connections(tenant_id, user_id, provider) WHERE status <> 'deleted';
CREATE INDEX IF NOT EXISTS provider_connections_tenant_idx ON provider_connections(tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS access_keys (
    id text PRIMARY KEY,
    tenant_id text NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    key_prefix text NOT NULL,
    key_hash bytea NOT NULL UNIQUE,
    secret_last4 text NOT NULL,
    allowed_models jsonb NOT NULL DEFAULT '[]'::jsonb,
    monthly_budget_micros bigint CHECK (monthly_budget_micros IS NULL OR monthly_budget_micros >= 0),
    rpm_limit integer CHECK (rpm_limit IS NULL OR rpm_limit > 0),
    concurrency_limit integer CHECK (concurrency_limit IS NULL OR concurrency_limit > 0),
    expires_at timestamptz,
    last_used_at timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS access_keys_tenant_idx ON access_keys(tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS model_routes (
    public_model_id text PRIMARY KEY,
    provider text NOT NULL CHECK (provider IN ('openai','deepseek')),
    upstream_model_id text NOT NULL,
    display_name text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    capabilities_json jsonb NOT NULL DEFAULT '[]'::jsonb,
    context_window integer NOT NULL DEFAULT 0,
    pricing_version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS pricing (
    version integer NOT NULL,
    public_model_id text NOT NULL,
    input_per_million_micros bigint NOT NULL,
    output_per_million_micros bigint NOT NULL,
    cached_input_per_million_micros bigint NOT NULL DEFAULT 0,
    valid_from timestamptz NOT NULL,
    valid_to timestamptz,
    PRIMARY KEY (version, public_model_id)
);

CREATE TABLE IF NOT EXISTS request_events (
    request_id text PRIMARY KEY,
    tenant_id text NOT NULL,
    user_id text NOT NULL,
    access_key_id text NOT NULL,
    access_key_name text NOT NULL DEFAULT '',
    connection_id text NOT NULL,
    provider text NOT NULL,
    public_model_id text NOT NULL,
    upstream_model_id text NOT NULL,
    started_at timestamptz NOT NULL,
    completed_at timestamptz,
    status_code integer NOT NULL DEFAULT 0,
    error_class text,
    usage_source text,
    input_tokens bigint NOT NULL DEFAULT 0,
    cached_input_tokens bigint NOT NULL DEFAULT 0,
    output_tokens bigint NOT NULL DEFAULT 0,
    cost_micros bigint NOT NULL DEFAULT 0,
    first_token_ms integer,
    duration_ms integer,
    client_ip_hash bytea
);
CREATE INDEX IF NOT EXISTS request_events_tenant_started_idx ON request_events(tenant_id, started_at DESC, request_id DESC);
CREATE INDEX IF NOT EXISTS request_events_key_idx ON request_events(access_key_id, started_at DESC);

CREATE TABLE IF NOT EXISTS admin_audit_logs (
    id text PRIMARY KEY,
    actor_user_id text NOT NULL,
    action text NOT NULL,
    target_type text NOT NULL,
    target_id text NOT NULL,
    summary text NOT NULL,
    request_id text,
    created_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS admin_audit_created_idx ON admin_audit_logs(created_at DESC);

INSERT INTO model_routes (public_model_id, provider, upstream_model_id, display_name, enabled, capabilities_json, context_window, pricing_version, created_at, updated_at)
VALUES
 ('openai/gpt-5.1', 'openai', 'gpt-5.1', 'GPT-5.1', true, '["stream","tools","reasoning","vision"]'::jsonb, 400000, 1, now(), now()),
 ('openai/gpt-5-mini', 'openai', 'gpt-5-mini', 'GPT-5 mini', true, '["stream","tools","reasoning"]'::jsonb, 400000, 1, now(), now()),
 ('openai/gpt-5-codex', 'openai', 'gpt-5-codex', 'GPT-5 Codex', true, '["stream","tools","reasoning"]'::jsonb, 400000, 1, now(), now()),
 ('deepseek/deepseek-chat', 'deepseek', 'deepseek-chat', 'DeepSeek V3.2', true, '["stream","tools"]'::jsonb, 128000, 1, now(), now()),
 ('deepseek/deepseek-reasoner', 'deepseek', 'deepseek-reasoner', 'DeepSeek Reasoner', true, '["stream","reasoning"]'::jsonb, 128000, 1, now(), now())
ON CONFLICT (public_model_id) DO NOTHING;

INSERT INTO pricing (version, public_model_id, input_per_million_micros, output_per_million_micros, cached_input_per_million_micros, valid_from)
VALUES
 (1, 'openai/gpt-5.1', 1250000, 10000000, 125000, '2026-01-01T00:00:00Z'),
 (1, 'openai/gpt-5-mini', 250000, 2000000, 25000, '2026-01-01T00:00:00Z'),
 (1, 'openai/gpt-5-codex', 1250000, 10000000, 125000, '2026-01-01T00:00:00Z'),
 (1, 'deepseek/deepseek-chat', 270000, 1100000, 0, '2026-01-01T00:00:00Z'),
 (1, 'deepseek/deepseek-reasoner', 550000, 2190000, 0, '2026-01-01T00:00:00Z')
ON CONFLICT (version, public_model_id) DO NOTHING;