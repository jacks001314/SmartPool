DROP INDEX IF EXISTS provider_connections_one_active_idx;

CREATE TABLE IF NOT EXISTS connection_models (
    connection_id text NOT NULL REFERENCES provider_connections(id) ON DELETE CASCADE,
    upstream_model_id text NOT NULL,
    discovered_at timestamptz NOT NULL,
    PRIMARY KEY (connection_id, upstream_model_id)
);

CREATE INDEX IF NOT EXISTS connection_models_upstream_idx
    ON connection_models (upstream_model_id);
