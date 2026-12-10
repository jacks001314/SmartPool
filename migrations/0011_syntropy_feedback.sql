CREATE TABLE IF NOT EXISTS syntropy_feedback_events (
    report_id text PRIMARY KEY,
    schema_version integer NOT NULL,
    fingerprint text NOT NULL,
    occurrence_count bigint NOT NULL CHECK (occurrence_count > 0),
    event_id text NOT NULL,
    tenant_id text NOT NULL,
    user_id text NOT NULL,
    access_key_id text NOT NULL,
    access_key_name text NOT NULL DEFAULT '',
    source text NOT NULL,
    kind text NOT NULL,
    severity text NOT NULL CHECK (severity IN ('info','warning','error','fatal')),
    component text,
    error_code text,
    message text,
    stack text,
    route text,
    window_id text,
    node_id text,
    agent_id text,
    task_id text,
    thread_id text,
    trace_id text,
    app_version text,
    build_version text,
    platform text,
    architecture text,
    occurred_at timestamptz NOT NULL,
    attributes jsonb NOT NULL DEFAULT '{}'::jsonb,
    master_id text,
    master_app_version text,
    master_platform text,
    master_architecture text,
    received_at timestamptz NOT NULL
);

CREATE INDEX IF NOT EXISTS syntropy_feedback_received_idx
    ON syntropy_feedback_events(received_at DESC);
CREATE INDEX IF NOT EXISTS syntropy_feedback_severity_received_idx
    ON syntropy_feedback_events(severity, received_at DESC);
CREATE INDEX IF NOT EXISTS syntropy_feedback_source_received_idx
    ON syntropy_feedback_events(source, received_at DESC);
CREATE INDEX IF NOT EXISTS syntropy_feedback_tenant_received_idx
    ON syntropy_feedback_events(tenant_id, received_at DESC);
