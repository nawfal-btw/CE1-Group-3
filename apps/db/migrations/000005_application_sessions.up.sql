CREATE TABLE application_sessions (
    sid text PRIMARY KEY CHECK (sid <> ''),
    user_id uuid NOT NULL REFERENCES users(id),
    created_at_utc timestamptz NOT NULL,
    expires_at_utc timestamptz NOT NULL,
    last_activity_at_utc timestamptz NOT NULL,
    revoked_at_utc timestamptz
);
