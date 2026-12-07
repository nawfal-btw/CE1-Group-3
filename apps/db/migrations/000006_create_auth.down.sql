-- Remove only the objects owned by the authentication migration.
BEGIN;
DROP TABLE auth.sessions;
DROP TABLE auth.login_transactions;
DROP TABLE auth.identities;
DROP SCHEMA auth;
COMMIT;
