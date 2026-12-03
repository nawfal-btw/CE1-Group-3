-- An assignment is a request to send one resource to one incident. Resources from different
-- agencies can be assigned to the same incident. Rows are never deleted: an assignment ends in
-- 'rejected', 'cancelled' or 'completed', so the full history of who was sent where is kept.
--
-- Lifecycle (the transitions themselves are enforced in internal/domain/assignments.go):
--
--   requested --accept--> accepted --complete--> completed
--       |                     |
--       +--reject--> rejected |
--       +--cancel--> cancelled <--cancel--+
--
-- requested_by is the dispatcher who asked for the resource. responded_by is the responder:
-- the person on the resource's agency side who accepted or rejected the request.
-- Both are user IDs from authentication; there is no users table yet, so they have no foreign key.
CREATE TABLE assignments (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    incident_id      uuid NOT NULL REFERENCES incidents (id),
    resource_id      uuid NOT NULL REFERENCES resources (id),
    -- The operator crewing the resource on this assignment, if known.
    -- TODO: add REFERENCES operators (id) once the operators table exists.
    operator_id      uuid,

    status           text NOT NULL DEFAULT 'requested',
    eta_utc          timestamptz,          -- estimated time of arrival, given by the responder

    requested_by     uuid NOT NULL,
    requested_at_utc timestamptz NOT NULL DEFAULT now(),
    responded_by     uuid,
    responded_at_utc timestamptz,
    ended_at_utc     timestamptz,

    CONSTRAINT assignments_status_valid
        CHECK (status IN ('requested', 'accepted', 'rejected', 'cancelled', 'completed')),
    -- Who responded and when are always stored together.
    CONSTRAINT assignments_responded_pair
        CHECK ((responded_by IS NULL) = (responded_at_utc IS NULL)),
    -- A request that is still waiting has no response; accepted, rejected and completed ones
    -- must have one. A cancelled assignment may have one or not (it can be cancelled before
    -- or after the responder accepted it).
    CONSTRAINT assignments_response_matches_status
        CHECK (
            (status = 'requested' AND responded_at_utc IS NULL)
            OR (status IN ('accepted', 'rejected', 'completed') AND responded_at_utc IS NOT NULL)
            OR status = 'cancelled'
        ),
    -- ended_at_utc is set exactly when the assignment reaches a final status.
    CONSTRAINT assignments_ended_pair
        CHECK ((status IN ('rejected', 'cancelled', 'completed')) = (ended_at_utc IS NOT NULL))
);

-- A resource can only be on one incident at a time: at most one active ('requested' or
-- 'accepted') assignment per resource. This is enforced by the database, so two dispatchers
-- requesting the same resource at the same moment cannot both succeed: the second insert fails
-- with a unique violation (SQLSTATE 23505), which the repository reports as "resource busy".
CREATE UNIQUE INDEX assignments_one_active_per_resource
    ON assignments (resource_id)
    WHERE status IN ('requested', 'accepted');

-- Speeds up "all assignments of incident X".
CREATE INDEX assignments_incident_id_idx ON assignments (incident_id);

-- Speeds up "assignment history of resource X" (the unique index above only covers active rows).
CREATE INDEX assignments_resource_id_idx ON assignments (resource_id);
