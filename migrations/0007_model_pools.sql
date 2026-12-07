ALTER TABLE provider_connections
    ADD COLUMN IF NOT EXISTS routing_priority integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS routing_weight integer NOT NULL DEFAULT 1;

ALTER TABLE provider_connections
    DROP CONSTRAINT IF EXISTS provider_connections_routing_priority_check,
    DROP CONSTRAINT IF EXISTS provider_connections_routing_weight_check;

ALTER TABLE provider_connections
    ADD CONSTRAINT provider_connections_routing_priority_check
        CHECK (routing_priority BETWEEN 0 AND 1000),
    ADD CONSTRAINT provider_connections_routing_weight_check
        CHECK (routing_weight BETWEEN 1 AND 100);
