ALTER TABLE assignments
    ADD COLUMN IF NOT EXISTS eta_utc timestamptz;
