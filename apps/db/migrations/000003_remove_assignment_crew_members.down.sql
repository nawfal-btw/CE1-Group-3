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
