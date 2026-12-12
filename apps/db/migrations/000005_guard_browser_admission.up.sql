ALTER TABLE public.users
    ADD COLUMN browser_login_blocked boolean NOT NULL DEFAULT false,
    ADD COLUMN browser_login_not_before_utc timestamptz NOT NULL DEFAULT '-infinity';
