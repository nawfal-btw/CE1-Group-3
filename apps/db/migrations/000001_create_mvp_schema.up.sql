CREATE TYPE incident_status AS ENUM ('open', 'in_progress', 'resolved', 'cancelled', 'closed');
CREATE TYPE incident_visibility_access_basis AS ENUM (
    'owner', 'coalition', 'resource_request', 'accepted_assignment'
);
CREATE TYPE assignment_status AS ENUM ('requested', 'accepted', 'rejected', 'cancelled', 'completed', 'freed');
CREATE TYPE assignment_proposal_status AS ENUM ('submitted', 'confirmed', 'rejected');
CREATE TYPE incident_contribution_status AS ENUM ('submitted', 'under_review', 'cancelled', 'decided');
CREATE TYPE incident_contribution_field_decision AS ENUM ('pending', 'merged', 'rejected');

CREATE TABLE agencies (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    description text,
    agency_type text NOT NULL,
    coalition_ids uuid[] NOT NULL DEFAULT '{}',
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    updated_at_utc timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE coalitions (
    id uuid PRIMARY KEY,
    name text NOT NULL UNIQUE,
    description text,
    agency_member_ids uuid[] NOT NULL DEFAULT '{}',
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    updated_at_utc timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id uuid PRIMARY KEY,
    agency_id uuid NOT NULL REFERENCES agencies (id),
    name text NOT NULL,
    role text NOT NULL CHECK (role IN ('dispatcher', 'responder', 'call_taker', 'site_administrator')),
    is_available boolean NOT NULL DEFAULT true,
    archived_at_utc timestamptz,
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    updated_at_utc timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX users_agency_id_idx ON users (agency_id);

CREATE TABLE resources (
    id uuid PRIMARY KEY,
    agency_id uuid NOT NULL REFERENCES agencies (id),
    display_name text NOT NULL,
    canonical_type text NOT NULL,
    is_available boolean NOT NULL DEFAULT true,
    is_operational boolean NOT NULL DEFAULT true,
    manned_by_user_id uuid REFERENCES users (id),
    attributes jsonb,
    archived_at_utc timestamptz,
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    updated_at_utc timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX resources_agency_id_idx ON resources (agency_id);

CREATE UNIQUE INDEX resources_one_manned_terminal_per_user_idx
    ON resources (manned_by_user_id)
    WHERE manned_by_user_id IS NOT NULL;

CREATE TABLE resource_locations (
    resource_id uuid PRIMARY KEY REFERENCES resources (id) ON DELETE CASCADE,
    latitude double precision NOT NULL,
    longitude double precision NOT NULL,
    recorded_at_utc timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT resource_locations_latitude_valid CHECK (latitude BETWEEN -90 AND 90),
    CONSTRAINT resource_locations_longitude_valid CHECK (longitude BETWEEN -180 AND 180)
);

CREATE TABLE incidents (
    id uuid PRIMARY KEY,
    owner_user_id uuid NOT NULL REFERENCES users (id),
    owner_agency_id uuid NOT NULL REFERENCES agencies (id),
    created_by_user_id uuid NOT NULL REFERENCES users (id),
    status incident_status NOT NULL DEFAULT 'open',
    incident_type text NOT NULL,
    priority text NOT NULL,
    description text,
    latitude double precision,
    longitude double precision,
    address text,
    proximate_landmarks text[],
    location_description text,
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    updated_at_utc timestamptz NOT NULL DEFAULT now(),
    resolved_at_utc timestamptz,
    cancelled_at_utc timestamptz,
    closed_at_utc timestamptz,
    version bigint NOT NULL DEFAULT 1,
    CONSTRAINT incidents_gis_pair CHECK ((latitude IS NULL) = (longitude IS NULL))
);

CREATE TABLE incident_options (
    incident_type text,
    priority text,
    CONSTRAINT incident_options_one_value CHECK (
        (incident_type IS NULL) <> (priority IS NULL)
    )
);

CREATE UNIQUE INDEX incident_options_type_unique_idx
    ON incident_options (incident_type)
    WHERE incident_type IS NOT NULL;

CREATE UNIQUE INDEX incident_options_priority_unique_idx
    ON incident_options (priority)
    WHERE priority IS NOT NULL;

CREATE INDEX incidents_owner_status_created_idx
    ON incidents (owner_agency_id, status, created_at_utc DESC);

CREATE TABLE incident_visibility (
    incident_id uuid NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
    agency_id uuid NOT NULL REFERENCES agencies (id),
    access_basis incident_visibility_access_basis NOT NULL,
    granted_at_utc timestamptz NOT NULL DEFAULT now(),
    revoked_at_utc timestamptz,
    PRIMARY KEY (incident_id, agency_id, access_basis),
    CONSTRAINT incident_visibility_revocation_valid
        CHECK (revoked_at_utc IS NULL OR revoked_at_utc >= granted_at_utc)
);

CREATE INDEX incident_visibility_active_agency_idx
    ON incident_visibility (agency_id, incident_id)
    WHERE revoked_at_utc IS NULL;

CREATE TABLE assignments (
    id uuid PRIMARY KEY,
    incident_id uuid NOT NULL REFERENCES incidents (id),
    resource_id uuid NOT NULL REFERENCES resources (id),
    requested_by_user_id uuid NOT NULL REFERENCES users (id),
    status assignment_status NOT NULL DEFAULT 'requested',
    requested_at_utc timestamptz NOT NULL DEFAULT now(),
    accepted_by_user_id uuid REFERENCES users (id),
    accepted_at_utc timestamptz,
    rejected_by_user_id uuid REFERENCES users (id),
    rejected_at_utc timestamptz,
    cancelled_by_user_id uuid REFERENCES users (id),
    cancelled_at_utc timestamptz,
    completed_by_user_id uuid REFERENCES users (id),
    completed_at_utc timestamptz,
    freed_by_user_id uuid REFERENCES users (id),
    freed_at_utc timestamptz,
    eta_utc timestamptz,
    request_note text
);

CREATE UNIQUE INDEX assignments_one_active_resource_idx
    ON assignments (resource_id)
    WHERE status IN ('requested'::assignment_status, 'accepted'::assignment_status);

CREATE INDEX assignments_incident_status_requested_idx
    ON assignments (incident_id, status, requested_at_utc DESC);

CREATE INDEX assignments_resource_requested_idx
    ON assignments (resource_id, requested_at_utc DESC);

CREATE TABLE assignment_proposals (
    id uuid PRIMARY KEY,
    incident_id uuid NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
    resource_id uuid NOT NULL REFERENCES resources (id),
    proposed_by_user_id uuid NOT NULL REFERENCES users (id),
    request_note text,
    status assignment_proposal_status NOT NULL DEFAULT 'submitted',
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    decided_at_utc timestamptz,
    decided_by_user_id uuid REFERENCES users (id),
    CONSTRAINT assignment_proposals_decision_pair CHECK (
        (status = 'submitted' AND decided_at_utc IS NULL AND decided_by_user_id IS NULL)
        OR (status IN ('confirmed', 'rejected') AND decided_at_utc IS NOT NULL AND decided_by_user_id IS NOT NULL)
    )
);

CREATE INDEX assignment_proposals_incident_status_created_idx
    ON assignment_proposals (incident_id, status, created_at_utc DESC);

CREATE TABLE assignment_crew_members (
    id uuid PRIMARY KEY,
    assignment_id uuid NOT NULL REFERENCES assignments (id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users (id),
    added_by_user_id uuid NOT NULL REFERENCES users (id),
    joined_at_utc timestamptz NOT NULL DEFAULT now(),
    left_at_utc timestamptz,
    removed_by_user_id uuid REFERENCES users (id),
    CONSTRAINT assignment_crew_members_departure_valid
        CHECK (left_at_utc IS NULL OR left_at_utc >= joined_at_utc),
    CONSTRAINT assignment_crew_members_removal_valid
        CHECK ((left_at_utc IS NULL) = (removed_by_user_id IS NULL))
);

CREATE UNIQUE INDEX assignment_crew_members_one_active_idx
    ON assignment_crew_members (assignment_id, user_id)
    WHERE left_at_utc IS NULL;

CREATE TABLE incident_contributions (
    id uuid PRIMARY KEY,
    incident_id uuid NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
    contributor_user_id uuid NOT NULL REFERENCES users (id),
    status incident_contribution_status NOT NULL DEFAULT 'submitted',
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    updated_at_utc timestamptz NOT NULL DEFAULT now(),
    reviewed_at_utc timestamptz,
    reviewed_by_user_id uuid REFERENCES users (id),
    cancelled_at_utc timestamptz,
    CONSTRAINT incident_contributions_review_pair
        CHECK ((reviewed_at_utc IS NULL) = (reviewed_by_user_id IS NULL))
);

CREATE INDEX incident_contributions_incident_status_created_idx
    ON incident_contributions (incident_id, status, created_at_utc DESC);

CREATE TABLE incident_contribution_fields (
    id uuid PRIMARY KEY,
    contribution_id uuid NOT NULL REFERENCES incident_contributions (id) ON DELETE CASCADE,
    field_name text NOT NULL,
    proposed_value jsonb NOT NULL,
    decision incident_contribution_field_decision NOT NULL DEFAULT 'pending',
    decided_at_utc timestamptz,
    decided_by_user_id uuid REFERENCES users (id),
    canonical_value_at_decision jsonb,
    UNIQUE (contribution_id, field_name),
    CONSTRAINT incident_contribution_fields_decision_pair CHECK (
        (decision = 'pending' AND decided_at_utc IS NULL AND decided_by_user_id IS NULL)
        OR (decision IN ('merged', 'rejected') AND decided_at_utc IS NOT NULL AND decided_by_user_id IS NOT NULL)
    )
);

CREATE TABLE incident_audit_events (
    id uuid PRIMARY KEY,
    incident_id uuid NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
    actor_user_id uuid REFERENCES users (id),
    event_type text NOT NULL,
    occurred_at_utc timestamptz NOT NULL DEFAULT now(),
    data jsonb
);

CREATE INDEX incident_audit_events_incident_occurred_idx
    ON incident_audit_events (incident_id, occurred_at_utc DESC);

CREATE FUNCTION prevent_incident_audit_event_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'incident_audit_events is append-only';
END;
$$;

CREATE TRIGGER incident_audit_events_append_only
    BEFORE UPDATE OR DELETE ON incident_audit_events
    FOR EACH ROW EXECUTE FUNCTION prevent_incident_audit_event_mutation();
