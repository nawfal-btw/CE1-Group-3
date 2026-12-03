ALTER TABLE assignments
    DROP CONSTRAINT IF EXISTS assignments_requested_by_fkey,
    DROP CONSTRAINT IF EXISTS assignments_responded_by_fkey,
    DROP CONSTRAINT IF EXISTS assignments_operator_id_fkey;

DROP TABLE IF EXISTS users;
