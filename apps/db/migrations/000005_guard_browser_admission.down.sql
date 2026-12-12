-- Rolling back removes browser recovery/admission protection; stop the API first.
ALTER TABLE public.users
    DROP COLUMN browser_login_blocked,
    DROP COLUMN browser_login_not_before_utc;
