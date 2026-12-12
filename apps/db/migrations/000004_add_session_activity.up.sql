ALTER TABLE auth.sessions ADD COLUMN last_activity_at_utc timestamptz;
UPDATE auth.sessions SET last_activity_at_utc = created_at_utc;
ALTER TABLE auth.sessions ALTER COLUMN last_activity_at_utc SET NOT NULL;
ALTER TABLE auth.sessions ADD CONSTRAINT sessions_activity_bounds
    CHECK (last_activity_at_utc <= expires_at_utc);

ALTER TABLE auth.login_transactions ADD COLUMN unlock_session_hash bytea
    REFERENCES auth.sessions(token_hash) ON DELETE CASCADE;
