ALTER TABLE users
    ADD COLUMN IF NOT EXISTS external_access_keys_enabled boolean NOT NULL DEFAULT false;

