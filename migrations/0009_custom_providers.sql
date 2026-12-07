ALTER TABLE provider_connections
    DROP CONSTRAINT IF EXISTS provider_connections_provider_check;

ALTER TABLE model_routes
    DROP CONSTRAINT IF EXISTS model_routes_provider_check;
