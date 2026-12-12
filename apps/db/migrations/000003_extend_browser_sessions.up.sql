-- Existing sessions cannot recover discarded refresh credentials; require a fresh login.
ALTER TABLE auth.sessions ADD COLUMN refresh_credentials bytea
    CHECK (refresh_credentials IS NULL OR octet_length(refresh_credentials) > 29);
