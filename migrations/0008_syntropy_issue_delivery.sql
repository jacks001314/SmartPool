ALTER TABLE feedback
    ADD COLUMN delivery_status text NOT NULL DEFAULT 'legacy',
    ADD COLUMN external_issue_number bigint,
    ADD COLUMN external_issue_url text,
    ADD COLUMN delivery_error text;

ALTER TABLE feedback
    ADD CONSTRAINT feedback_delivery_status_check
    CHECK (delivery_status IN ('legacy','pending','uploaded','failed'));
