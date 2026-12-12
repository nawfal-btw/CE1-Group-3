ALTER TABLE auth.login_transactions DROP COLUMN unlock_session_hash;
ALTER TABLE auth.sessions DROP CONSTRAINT sessions_activity_bounds;
ALTER TABLE auth.sessions DROP COLUMN last_activity_at_utc;
