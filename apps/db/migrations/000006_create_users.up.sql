-- Users are the people who work with the application: dispatchers, operators, responders and
-- administrators. Each one belongs to an agency.
--
-- Roles are NOT stored here: they come from the identity provider (Keycloak realm roles
-- 'dispatcher', 'operator', 'responder', 'administrator') with every authenticated request.
-- This table only holds what the identity provider does not know, above all the agency.
-- users.id is the same ID the authentication layer gives the person (Identity.SubjectID).
CREATE TABLE users (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    canon_id        text UNIQUE,            -- identifier shared with other systems
    agency_id       uuid NOT NULL REFERENCES agencies (id),
    name            text NOT NULL,
    email           text UNIQUE,
    phone           text,
    availability    text NOT NULL DEFAULT 'available',
    archived_at_utc timestamptz,            -- set when archived; NULL = active. Rows are never deleted.
    created_at_utc  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT users_availability_valid CHECK (availability IN ('available', 'unavailable'))
);

-- Speeds up "all users of agency X".
CREATE INDEX users_agency_id_idx ON users (agency_id);

-- The people on an assignment are users. NOT VALID: Postgres checks every new or changed row,
-- but does not check rows that already exist. Local databases may have assignments created with
-- the old placeholder user ID before this table existed; on an empty database it makes no difference.
ALTER TABLE assignments
    ADD CONSTRAINT assignments_requested_by_fkey FOREIGN KEY (requested_by) REFERENCES users (id) NOT VALID,
    ADD CONSTRAINT assignments_responded_by_fkey FOREIGN KEY (responded_by) REFERENCES users (id) NOT VALID,
    ADD CONSTRAINT assignments_operator_id_fkey  FOREIGN KEY (operator_id)  REFERENCES users (id) NOT VALID;
