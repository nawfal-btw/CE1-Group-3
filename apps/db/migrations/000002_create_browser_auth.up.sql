CREATE SCHEMA auth;

CREATE TABLE auth.login_transactions (
    state_hash bytea PRIMARY KEY CHECK (octet_length(state_hash) = 32),
    browser_hash bytea NOT NULL CHECK (octet_length(browser_hash) = 32),
    nonce_hash bytea NOT NULL CHECK (octet_length(nonce_hash) = 32),
    pkce_verifier text NOT NULL CHECK (length(pkce_verifier) BETWEEN 43 AND 128),
    created_at_utc timestamptz NOT NULL,
    expires_at_utc timestamptz NOT NULL,
    CHECK (expires_at_utc > created_at_utc AND expires_at_utc <= created_at_utc + interval '5 minutes')
);

CREATE TABLE auth.sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id uuid NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    created_at_utc timestamptz NOT NULL,
    expires_at_utc timestamptz NOT NULL,
    token_expires_at_utc timestamptz NOT NULL,
    CHECK (expires_at_utc > created_at_utc AND expires_at_utc <= created_at_utc + interval '12 hours'),
    CHECK (token_expires_at_utc > created_at_utc AND token_expires_at_utc <= expires_at_utc)
);
