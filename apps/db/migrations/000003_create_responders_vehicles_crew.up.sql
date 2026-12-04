-- Final resource model: responders + vehicles + crew (many-to-many).
CREATE TABLE responders (
    id                   uuid PRIMARY KEY,
    agency_id            uuid NOT NULL REFERENCES agencies (id),
    name                 text NOT NULL,
    age                  smallint,
    rank                 text,
    available            boolean NOT NULL DEFAULT false,
    on_incident          boolean NOT NULL DEFAULT false,
    current_incident_id  uuid REFERENCES incidents (id),
    latitude             double precision,
    longitude            double precision,
    archived             boolean NOT NULL DEFAULT false,
    created_at_utc       timestamptz,
    updated_at_utc       timestamptz,

    CONSTRAINT responders_gis_pair CHECK ((latitude IS NULL) = (longitude IS NULL)),
    CONSTRAINT responders_incident_pair CHECK (
        (on_incident = false AND current_incident_id IS NULL)
        OR (on_incident = true AND current_incident_id IS NOT NULL)
    )
);

CREATE TABLE vehicles (
    id                   uuid PRIMARY KEY,
    agency_id            uuid NOT NULL REFERENCES agencies (id),
    name                 text NOT NULL,
    brand                text,
    age                  smallint,
    available            boolean NOT NULL DEFAULT false,
    on_incident          boolean NOT NULL DEFAULT false,
    current_incident_id  uuid REFERENCES incidents (id),
    latitude             double precision,
    longitude            double precision,
    archived             boolean NOT NULL DEFAULT false,
    created_at_utc       timestamptz,
    updated_at_utc       timestamptz,

    CONSTRAINT vehicles_gis_pair CHECK ((latitude IS NULL) = (longitude IS NULL)),
    CONSTRAINT vehicles_incident_pair CHECK (
        (on_incident = false AND current_incident_id IS NULL)
        OR (on_incident = true AND current_incident_id IS NOT NULL)
    )
);

-- Assigned crew; is_current = handling the vehicle right now.
CREATE TABLE vehicle_crew (
    vehicle_id   uuid NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    responder_id uuid NOT NULL REFERENCES responders (id) ON DELETE CASCADE,
    is_current   boolean NOT NULL DEFAULT false,
    PRIMARY KEY (vehicle_id, responder_id)
);

CREATE INDEX responders_agency_id_idx ON responders (agency_id);
CREATE INDEX vehicles_agency_id_idx ON vehicles (agency_id);
CREATE INDEX vehicle_crew_responder_id_idx ON vehicle_crew (responder_id);
CREATE INDEX vehicle_crew_current_idx ON vehicle_crew (vehicle_id) WHERE is_current = true;
