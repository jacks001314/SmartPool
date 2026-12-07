CREATE TABLE IF NOT EXISTS feedback (
    id text PRIMARY KEY,
    tenant_id text NOT NULL,
    user_id text NOT NULL,
    category text NOT NULL CHECK (category IN ('bug','feature','experience','other')),
    message text NOT NULL CHECK (char_length(message) BETWEEN 10 AND 4000),
    page_url text,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','in_progress','resolved')),
    admin_note text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    resolved_at timestamptz
);

CREATE INDEX IF NOT EXISTS feedback_status_created_idx
    ON feedback(status, created_at DESC);
CREATE INDEX IF NOT EXISTS feedback_user_created_idx
    ON feedback(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS request_events_user_started_idx
    ON request_events(user_id, started_at DESC);
