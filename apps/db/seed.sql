-- PoC database bootstrap and local development fixtures. The file is intended
-- to run once when the PostgreSQL data volume is initialized.

-- This file is the complete fresh-database bootstrap for the PoC. PostgreSQL
-- executes it once when the data volume is initialized.
CREATE TYPE incident_status AS ENUM ('open', 'in_progress', 'resolved', 'cancelled', 'closed');
CREATE TYPE assignment_status AS ENUM ('requested', 'accepted', 'rejected', 'cancelled', 'completed', 'freed');

CREATE TABLE agencies (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    description text,
    agency_type text NOT NULL,
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    updated_at_utc timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id uuid PRIMARY KEY,
    agency_id uuid NOT NULL REFERENCES agencies (id),
    agency_name text NOT NULL,
    name text NOT NULL,
    role text NOT NULL CHECK (role IN ('dispatcher', 'responder', 'call_taker', 'site_administrator')),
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
    terminal_secret text,
    archived_at_utc timestamptz,
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    updated_at_utc timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT resources_terminal_secret_nonblank
        CHECK (terminal_secret IS NULL OR terminal_secret ~ '[^[:space:]]')
);

CREATE INDEX resources_agency_id_idx ON resources (agency_id);
CREATE UNIQUE INDEX resources_one_manned_terminal_per_user_idx
    ON resources (manned_by_user_id) WHERE manned_by_user_id IS NOT NULL;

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
    CONSTRAINT incident_options_one_value CHECK ((incident_type IS NULL) <> (priority IS NULL))
);

CREATE UNIQUE INDEX incident_options_type_unique_idx
    ON incident_options (incident_type) WHERE incident_type IS NOT NULL;
CREATE UNIQUE INDEX incident_options_priority_unique_idx
    ON incident_options (priority) WHERE priority IS NOT NULL;
CREATE INDEX incidents_owner_status_created_idx
    ON incidents (owner_agency_id, status, created_at_utc DESC);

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
    request_note text
);

CREATE UNIQUE INDEX assignments_one_active_resource_idx
    ON assignments (resource_id)
    WHERE status IN ('requested'::assignment_status, 'accepted'::assignment_status);
CREATE INDEX assignments_incident_status_requested_idx
    ON assignments (incident_id, status, requested_at_utc DESC);
CREATE INDEX assignments_resource_requested_idx
    ON assignments (resource_id, requested_at_utc DESC);

INSERT INTO agencies (id, name, description, agency_type, created_at_utc, updated_at_utc) VALUES
    ('a0000000-0000-0000-0000-000000000001', 'Fire Aalborg', 'Urban fire and rescue service', 'fire', '2026-01-01 09:00:00+00', '2026-01-01 09:00:00+00'),
    ('a0000000-0000-0000-0000-000000000002', 'Region Nord EMS', 'Regional emergency medical service', 'ems', '2026-01-01 09:05:00+00', '2026-01-01 09:05:00+00'),
    ('a0000000-0000-0000-0000-000000000003', 'North Jutland Police', 'Police emergency response unit', 'police', '2026-01-01 09:10:00+00', '2026-01-01 09:10:00+00'),
    ('a0000000-0000-0000-0000-000000000004', 'Aalborg Dispatch Centre', 'Regional emergency call and dispatch centre', 'dispatch', '2026-01-01 09:15:00+00', '2026-01-01 09:15:00+00'),
    ('a0000000-0000-0000-0000-000000000005', 'Skagen Independent Rescue', 'Independent rescue agency', 'rescue', '2026-01-01 09:20:00+00', '2026-01-01 09:20:00+00')
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    agency_type = EXCLUDED.agency_type,
    updated_at_utc = EXCLUDED.updated_at_utc;

-- Four accounts have matching Keycloak users: dispatcher, responder, calltaker, and siteadmin.
-- The remaining users provide ownership, archive, and visibility test cases.
INSERT INTO users (id, agency_id, agency_name, name, role, archived_at_utc, created_at_utc, updated_at_utc) VALUES
    ('d0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'Aalborg Dispatch Centre', 'Dana Dispatcher', 'dispatcher', NULL, '2026-01-02 08:00:00+00', '2026-01-02 08:00:00+00'),
    ('e0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000002', 'Region Nord EMS', 'Oliver Responder', 'responder', NULL, '2026-01-02 08:05:00+00', '2026-01-02 08:05:00+00'),
    ('f0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'Aalborg Dispatch Centre', 'Casey Calltaker', 'call_taker', NULL, '2026-01-02 08:10:00+00', '2026-01-02 08:10:00+00'),
    ('c0000000-0000-0000-0000-000000000010', 'a0000000-0000-0000-0000-000000000001', 'Fire Aalborg', 'Sam Site Administrator', 'site_administrator', NULL, '2026-01-02 08:15:00+00', '2026-01-02 08:15:00+00'),
    ('d0000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000004', 'Aalborg Dispatch Centre', 'Morgan Dispatcher', 'dispatcher', NULL, '2026-01-02 08:20:00+00', '2026-01-02 08:20:00+00'),
    ('d0000000-0000-0000-0000-000000000003', 'a0000000-0000-0000-0000-000000000002', 'Region Nord EMS', 'Emil EMS Dispatcher', 'dispatcher', NULL, '2026-01-02 08:25:00+00', '2026-01-02 08:25:00+00'),
    ('d0000000-0000-0000-0000-000000000004', 'a0000000-0000-0000-0000-000000000005', 'Skagen Independent Rescue', 'Sofie Skagen Dispatcher', 'dispatcher', NULL, '2026-01-02 08:30:00+00', '2026-01-02 08:30:00+00'),
    ('e0000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000002', 'Region Nord EMS', 'Freja Paramedic', 'responder', NULL, '2026-01-02 08:35:00+00', '2026-01-02 08:35:00+00'),
    ('e0000000-0000-0000-0000-000000000003', 'a0000000-0000-0000-0000-000000000001', 'Fire Aalborg', 'Lucas Firefighter', 'responder', NULL, '2026-01-02 08:40:00+00', '2026-01-02 08:40:00+00'),
    ('e0000000-0000-0000-0000-000000000004', 'a0000000-0000-0000-0000-000000000003', 'North Jutland Police', 'Nora Retired Officer', 'responder', '2026-02-01 12:00:00+00', '2026-01-02 08:45:00+00', '2026-02-01 12:00:00+00')
ON CONFLICT (id) DO UPDATE SET
    agency_id = EXCLUDED.agency_id,
    agency_name = EXCLUDED.agency_name,
    name = EXCLUDED.name,
    role = EXCLUDED.role,
    archived_at_utc = EXCLUDED.archived_at_utc,
    updated_at_utc = EXCLUDED.updated_at_utc;

INSERT INTO incident_options (incident_type, priority) VALUES
    ('structure_fire', NULL),
    ('medical_emergency', NULL),
    ('traffic_collision', NULL),
    ('hazmat', NULL),
    ('water_rescue', NULL),
    (NULL, 'low'),
    (NULL, 'medium'),
    (NULL, 'high'),
    (NULL, 'critical')
ON CONFLICT DO NOTHING;

-- Resources cover available, unavailable, unmanned, nonoperational, and archived records.
INSERT INTO resources (id, agency_id, display_name, canonical_type, is_available, is_operational, manned_by_user_id, attributes, terminal_secret, archived_at_utc, created_at_utc, updated_at_utc) VALUES
    ('b0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000001', 'Engine A1', 'fire_engine', false, true, 'e0000000-0000-0000-0000-000000000003', '{"radioCallsign":"ENGINE-A1","waterLitres":3000}', 'engine-a1-demo-secret', NULL, '2026-01-03 08:00:00+00', '2026-03-01 10:00:00+00'),
    ('b0000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000001', 'Ladder A2', 'ladder_truck', true, true, NULL, '{"radioCallsign":"LADDER-A2","ladderMetres":32}', 'ladder-a2-demo-secret', NULL, '2026-01-03 08:05:00+00', '2026-01-03 08:05:00+00'),
    ('b0000000-0000-0000-0000-000000000003', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 12', 'ambulance', false, true, 'e0000000-0000-0000-0000-000000000001', '{"radioCallsign":"AMB-12","advancedLifeSupport":true}', 'ambulance-12-demo-secret', NULL, '2026-01-03 08:10:00+00', '2026-03-01 10:05:00+00'),
    ('b0000000-0000-0000-0000-000000000004', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 14', 'ambulance', true, false, NULL, '{"radioCallsign":"AMB-14","maintenanceReason":"oxygen system inspection"}', 'ambulance-14-demo-secret', NULL, '2026-01-03 08:15:00+00', '2026-02-20 09:00:00+00'),
    ('b0000000-0000-0000-0000-000000000005', 'a0000000-0000-0000-0000-000000000003', 'Patrol Car 7', 'police_car', true, true, NULL, '{"radioCallsign":"PATROL-7"}', 'patrol-7-demo-secret', NULL, '2026-01-03 08:20:00+00', '2026-01-03 08:20:00+00'),
    ('b0000000-0000-0000-0000-000000000006', 'a0000000-0000-0000-0000-000000000001', 'Retired Tanker 3', 'water_tanker', true, false, NULL, NULL, 'tanker-3-demo-secret', '2026-02-15 12:00:00+00', '2026-01-03 08:25:00+00', '2026-02-15 12:00:00+00'),
    ('b0000000-0000-0000-0000-000000000007', 'a0000000-0000-0000-0000-000000000002', 'Rapid Response 2', 'rapid_response', true, true, 'e0000000-0000-0000-0000-000000000002', '{"radioCallsign":"RR-2","doctorOnBoard":true}', 'rapid-response-2-demo-secret', NULL, '2026-01-03 08:30:00+00', '2026-01-03 08:30:00+00'),
    ('b0000000-0000-0000-0000-000000000008', 'a0000000-0000-0000-0000-000000000005', 'Skagen Rescue Boat', 'rescue_boat', true, true, NULL, '{"radioCallsign":"SKAGEN-BOAT","capacity":8}', 'skagen-boat-demo-secret', NULL, '2026-01-03 08:35:00+00', '2026-01-03 08:35:00+00')
ON CONFLICT (id) DO UPDATE SET
    agency_id = EXCLUDED.agency_id,
    display_name = EXCLUDED.display_name,
    canonical_type = EXCLUDED.canonical_type,
    is_available = EXCLUDED.is_available,
    is_operational = EXCLUDED.is_operational,
    manned_by_user_id = EXCLUDED.manned_by_user_id,
    attributes = EXCLUDED.attributes,
    terminal_secret = EXCLUDED.terminal_secret,
    archived_at_utc = EXCLUDED.archived_at_utc,
    updated_at_utc = EXCLUDED.updated_at_utc;

INSERT INTO resource_locations (resource_id, latitude, longitude, recorded_at_utc) VALUES
    ('b0000000-0000-0000-0000-000000000001', 57.0488, 9.9217, '2026-03-01 10:00:00+00'),
    ('b0000000-0000-0000-0000-000000000003', 57.0440, 9.9110, '2026-03-01 10:05:00+00'),
    ('b0000000-0000-0000-0000-000000000007', 57.0310, 9.9500, '2026-03-01 10:10:00+00')
ON CONFLICT (resource_id) DO UPDATE SET
    latitude = EXCLUDED.latitude,
    longitude = EXCLUDED.longitude,
    recorded_at_utc = EXCLUDED.recorded_at_utc;

-- Fifteen extra resources so the dispatcher's resource table has realistic data to sort and
-- filter. Ten are operational and manned (requestable), three
-- unmanned and two out of service. Each manned resource needs its own responder, because one user
-- can staff only one terminal (resources_one_manned_terminal_per_user_idx). These responders have no
-- Keycloak login: they only crew the vehicles.
INSERT INTO users (id, agency_id, agency_name, name, role, archived_at_utc, created_at_utc, updated_at_utc) VALUES
    ('e0000000-0000-0000-0000-000000000010', 'a0000000-0000-0000-0000-000000000001', 'Fire Aalborg', 'Mads Firefighter', 'responder', NULL, '2026-01-04 08:00:00+00', '2026-01-04 08:00:00+00'),
    ('e0000000-0000-0000-0000-000000000011', 'a0000000-0000-0000-0000-000000000001', 'Fire Aalborg', 'Ida Firefighter', 'responder', NULL, '2026-01-04 08:01:00+00', '2026-01-04 08:01:00+00'),
    ('e0000000-0000-0000-0000-000000000012', 'a0000000-0000-0000-0000-000000000001', 'Fire Aalborg', 'Jonas Firefighter', 'responder', NULL, '2026-01-04 08:02:00+00', '2026-01-04 08:02:00+00'),
    ('e0000000-0000-0000-0000-000000000013', 'a0000000-0000-0000-0000-000000000001', 'Fire Aalborg', 'Clara Hazmat Technician', 'responder', NULL, '2026-01-04 08:03:00+00', '2026-01-04 08:03:00+00'),
    ('e0000000-0000-0000-0000-000000000014', 'a0000000-0000-0000-0000-000000000001', 'Fire Aalborg', 'Victor Station Officer', 'responder', NULL, '2026-01-04 08:04:00+00', '2026-01-04 08:04:00+00'),
    ('e0000000-0000-0000-0000-000000000015', 'a0000000-0000-0000-0000-000000000002', 'Region Nord EMS', 'Astrid Paramedic', 'responder', NULL, '2026-01-04 08:05:00+00', '2026-01-04 08:05:00+00'),
    ('e0000000-0000-0000-0000-000000000016', 'a0000000-0000-0000-0000-000000000002', 'Region Nord EMS', 'William Paramedic', 'responder', NULL, '2026-01-04 08:06:00+00', '2026-01-04 08:06:00+00'),
    ('e0000000-0000-0000-0000-000000000017', 'a0000000-0000-0000-0000-000000000002', 'Region Nord EMS', 'Karla Emergency Doctor', 'responder', NULL, '2026-01-04 08:07:00+00', '2026-01-04 08:07:00+00'),
    ('e0000000-0000-0000-0000-000000000018', 'a0000000-0000-0000-0000-000000000002', 'Region Nord EMS', 'Oscar EMT', 'responder', NULL, '2026-01-04 08:08:00+00', '2026-01-04 08:08:00+00'),
    ('e0000000-0000-0000-0000-000000000019', 'a0000000-0000-0000-0000-000000000003', 'North Jutland Police', 'Sara Police Officer', 'responder', NULL, '2026-01-04 08:09:00+00', '2026-01-04 08:09:00+00')
ON CONFLICT (id) DO UPDATE SET
    agency_id = EXCLUDED.agency_id,
    agency_name = EXCLUDED.agency_name,
    name = EXCLUDED.name,
    role = EXCLUDED.role,
    archived_at_utc = EXCLUDED.archived_at_utc,
    updated_at_utc = EXCLUDED.updated_at_utc;

INSERT INTO resources (id, agency_id, display_name, canonical_type, is_available, is_operational, manned_by_user_id, attributes, archived_at_utc, created_at_utc, updated_at_utc) VALUES
    -- Fire Aalborg
    ('b0000000-0000-0000-0000-000000000101', 'a0000000-0000-0000-0000-000000000001', 'Engine A3', 'fire_engine', true, true, 'e0000000-0000-0000-0000-000000000010', '{"radioCallsign":"ENGINE-A3","waterLitres":3000,"crewSeats":6}', NULL, '2026-01-05 08:00:00+00', '2026-01-05 08:00:00+00'),
    ('b0000000-0000-0000-0000-000000000102', 'a0000000-0000-0000-0000-000000000001', 'Engine B1', 'fire_engine', true, true, 'e0000000-0000-0000-0000-000000000011', '{"radioCallsign":"ENGINE-B1","waterLitres":2500,"crewSeats":6}', NULL, '2026-01-05 08:01:00+00', '2026-01-05 08:01:00+00'),
    ('b0000000-0000-0000-0000-000000000103', 'a0000000-0000-0000-0000-000000000001', 'Ladder B2', 'ladder_truck', true, true, 'e0000000-0000-0000-0000-000000000012', '{"radioCallsign":"LADDER-B2","ladderMetres":42}', NULL, '2026-01-05 08:02:00+00', '2026-01-05 08:02:00+00'),
    ('b0000000-0000-0000-0000-000000000104', 'a0000000-0000-0000-0000-000000000001', 'Hazmat Unit 1', 'hazmat_unit', true, true, 'e0000000-0000-0000-0000-000000000013', '{"radioCallsign":"HAZMAT-1","decontaminationTent":true,"gasDetectors":4}', NULL, '2026-01-05 08:03:00+00', '2026-01-05 08:03:00+00'),
    ('b0000000-0000-0000-0000-000000000105', 'a0000000-0000-0000-0000-000000000001', 'Command Car F1', 'command_vehicle', true, true, 'e0000000-0000-0000-0000-000000000014', '{"radioCallsign":"COMMAND-F1","droneOnBoard":true}', NULL, '2026-01-05 08:04:00+00', '2026-01-05 08:04:00+00'),
    ('b0000000-0000-0000-0000-000000000106', 'a0000000-0000-0000-0000-000000000001', 'Water Tanker 5', 'water_tanker', true, true, NULL, '{"radioCallsign":"TANKER-5","waterLitres":12000}', NULL, '2026-01-05 08:05:00+00', '2026-01-05 08:05:00+00'),
    ('b0000000-0000-0000-0000-000000000107', 'a0000000-0000-0000-0000-000000000001', 'Rescue Unit R1', 'rescue_unit', true, false, NULL, '{"radioCallsign":"RESCUE-R1","hydraulicCutters":true,"maintenanceReason":"cutter pump replacement"}', NULL, '2026-01-05 08:06:00+00', '2026-01-05 08:06:00+00'),
    -- Region Nord EMS
    ('b0000000-0000-0000-0000-000000000108', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 21', 'ambulance', true, true, 'e0000000-0000-0000-0000-000000000015', '{"radioCallsign":"AMB-21","advancedLifeSupport":true}', NULL, '2026-01-05 08:07:00+00', '2026-01-05 08:07:00+00'),
    ('b0000000-0000-0000-0000-000000000109', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 22', 'ambulance', true, true, 'e0000000-0000-0000-0000-000000000016', '{"radioCallsign":"AMB-22","advancedLifeSupport":false}', NULL, '2026-01-05 08:08:00+00', '2026-01-05 08:08:00+00'),
    ('b0000000-0000-0000-0000-000000000110', 'a0000000-0000-0000-0000-000000000002', 'Mobile ICU 1', 'mobile_icu', true, true, 'e0000000-0000-0000-0000-000000000017', '{"radioCallsign":"ICU-1","doctorOnBoard":true,"ventilator":true}', NULL, '2026-01-05 08:09:00+00', '2026-01-05 08:09:00+00'),
    ('b0000000-0000-0000-0000-000000000111', 'a0000000-0000-0000-0000-000000000002', 'Rapid Response 3', 'rapid_response', true, true, 'e0000000-0000-0000-0000-000000000018', '{"radioCallsign":"RR-3","doctorOnBoard":false}', NULL, '2026-01-05 08:10:00+00', '2026-01-05 08:10:00+00'),
    ('b0000000-0000-0000-0000-000000000112', 'a0000000-0000-0000-0000-000000000002', 'Patient Transport 4', 'patient_transport', true, true, NULL, '{"radioCallsign":"PT-4","wheelchairAccessible":true}', NULL, '2026-01-05 08:11:00+00', '2026-01-05 08:11:00+00'),
    ('b0000000-0000-0000-0000-000000000113', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 23', 'ambulance', true, false, NULL, '{"radioCallsign":"AMB-23","maintenanceReason":"brake service"}', NULL, '2026-01-05 08:12:00+00', '2026-01-05 08:12:00+00'),
    -- North Jutland Police (not visible to the dispatch centre)
    ('b0000000-0000-0000-0000-000000000114', 'a0000000-0000-0000-0000-000000000003', 'Patrol Car 9', 'police_car', true, true, 'e0000000-0000-0000-0000-000000000019', '{"radioCallsign":"PATROL-9"}', NULL, '2026-01-05 08:13:00+00', '2026-01-05 08:13:00+00'),
    ('b0000000-0000-0000-0000-000000000115', 'a0000000-0000-0000-0000-000000000003', 'K9 Unit 2', 'k9_unit', true, true, NULL, '{"radioCallsign":"K9-2","dogs":1}', NULL, '2026-01-05 08:14:00+00', '2026-01-05 08:14:00+00')
ON CONFLICT (id) DO UPDATE SET
    agency_id = EXCLUDED.agency_id,
    display_name = EXCLUDED.display_name,
    canonical_type = EXCLUDED.canonical_type,
    is_available = EXCLUDED.is_available,
    is_operational = EXCLUDED.is_operational,
    manned_by_user_id = EXCLUDED.manned_by_user_id,
    attributes = EXCLUDED.attributes,
    archived_at_utc = EXCLUDED.archived_at_utc,
    updated_at_utc = EXCLUDED.updated_at_utc;

-- Positions around Aalborg (and one police car further out), reported this morning.
INSERT INTO resource_locations (resource_id, latitude, longitude, recorded_at_utc) VALUES
    ('b0000000-0000-0000-0000-000000000101', 57.0565, 9.9380, '2026-12-13 07:40:00+00'),
    ('b0000000-0000-0000-0000-000000000102', 57.0230, 9.8800, '2026-12-13 07:42:00+00'),
    ('b0000000-0000-0000-0000-000000000103', 57.0610, 9.9050, '2026-12-13 07:45:00+00'),
    ('b0000000-0000-0000-0000-000000000104', 57.0350, 9.9700, '2026-12-13 07:30:00+00'),
    ('b0000000-0000-0000-0000-000000000105', 57.0475, 9.9190, '2026-12-13 07:50:00+00'),
    ('b0000000-0000-0000-0000-000000000106', 57.0700, 9.8600, '2026-12-13 06:55:00+00'),
    ('b0000000-0000-0000-0000-000000000107', 57.0400, 9.9000, '2026-12-12 16:00:00+00'),
    ('b0000000-0000-0000-0000-000000000108', 57.0505, 9.9260, '2026-12-13 07:55:00+00'),
    ('b0000000-0000-0000-0000-000000000109', 57.0180, 9.9600, '2026-12-13 07:35:00+00'),
    ('b0000000-0000-0000-0000-000000000110', 57.0420, 9.9450, '2026-12-13 07:20:00+00'),
    ('b0000000-0000-0000-0000-000000000111', 57.0600, 9.9700, '2026-12-13 07:48:00+00'),
    ('b0000000-0000-0000-0000-000000000112', 57.0330, 9.9150, '2026-12-13 07:10:00+00'),
    ('b0000000-0000-0000-0000-000000000113', 57.0465, 9.9290, '2026-12-11 12:00:00+00'),
    ('b0000000-0000-0000-0000-000000000114', 57.0900, 9.9500, '2026-12-13 07:58:00+00'),
    ('b0000000-0000-0000-0000-000000000115', 57.0380, 9.9550, '2026-12-13 07:25:00+00')
ON CONFLICT (resource_id) DO UPDATE SET
    latitude = EXCLUDED.latitude,
    longitude = EXCLUDED.longitude,
    recorded_at_utc = EXCLUDED.recorded_at_utc;

-- Dana owns the first five incidents and can mutate those in valid states.
INSERT INTO incidents (id, owner_user_id, owner_agency_id, created_by_user_id, status, incident_type, priority, description, latitude, longitude, address, location_description, created_at_utc, updated_at_utc, resolved_at_utc, cancelled_at_utc, closed_at_utc, version) VALUES
    ('10000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'open', 'structure_fire', 'critical', 'Smoke visible from a third-floor apartment', 57.0488, 9.9217, '12 Vesterbro, Aalborg', 'Rear courtyard access is narrow', '2026-03-01 09:00:00+00', '2026-03-01 09:00:00+00', NULL, NULL, NULL, 1),
    ('10000000-0000-0000-0000-000000000002', 'd0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'in_progress', 'medical_emergency', 'high', 'Cyclist struck by vehicle; conscious but injured', 57.0440, 9.9110, 'Boulevarden and Danmarksgade, Aalborg', 'Patient is on the east pavement', '2026-03-01 09:10:00+00', '2026-03-01 09:25:00+00', NULL, NULL, NULL, 2),
    ('10000000-0000-0000-0000-000000000003', 'd0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'resolved', 'hazmat', 'medium', 'Small diesel spill contained by fire crew', 57.0600, 9.9300, 'Aalborg Harbour', NULL, '2026-02-28 14:00:00+00', '2026-02-28 15:30:00+00', '2026-02-28 15:30:00+00', NULL, NULL, 3),
    ('10000000-0000-0000-0000-000000000004', 'd0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'cancelled', 'traffic_collision', 'low', 'Duplicate report; no collision found', NULL, NULL, 'E45 northbound exit 24', NULL, '2026-02-28 16:00:00+00', '2026-02-28 16:10:00+00', NULL, '2026-02-28 16:10:00+00', NULL, 2),
    ('10000000-0000-0000-0000-000000000005', 'd0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'closed', 'water_rescue', 'high', 'Kayaker recovered safely', 57.0660, 9.9000, NULL, 'West side of the marina', '2026-02-27 11:00:00+00', '2026-02-27 13:00:00+00', '2026-02-27 12:30:00+00', NULL, '2026-02-27 13:00:00+00', 4),
    ('10000000-0000-0000-0000-000000000006', 'd0000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'open', 'medical_emergency', 'medium', 'Welfare check requested by neighbour', NULL, NULL, '4 Kastetvej, Aalborg', NULL, '2026-03-01 09:30:00+00', '2026-03-01 09:30:00+00', NULL, NULL, NULL, 1),
    ('10000000-0000-0000-0000-000000000007', 'd0000000-0000-0000-0000-000000000003', 'a0000000-0000-0000-0000-000000000002', 'f0000000-0000-0000-0000-000000000001', 'open', 'traffic_collision', 'high', 'Two-car collision with possible entrapment', 57.0200, 9.9400, 'Hobrovej, Aalborg', NULL, '2026-03-01 09:40:00+00', '2026-03-01 09:40:00+00', NULL, NULL, NULL, 1),
    ('10000000-0000-0000-0000-000000000008', 'd0000000-0000-0000-0000-000000000004', 'a0000000-0000-0000-0000-000000000005', 'd0000000-0000-0000-0000-000000000004', 'open', 'water_rescue', 'critical', 'Fishing vessel taking on water', 57.7200, 10.5900, 'Skagen Harbour', NULL, '2026-03-01 09:50:00+00', '2026-03-01 09:50:00+00', NULL, NULL, NULL, 1)
ON CONFLICT (id) DO UPDATE SET
    owner_user_id = EXCLUDED.owner_user_id,
    owner_agency_id = EXCLUDED.owner_agency_id,
    created_by_user_id = EXCLUDED.created_by_user_id,
    status = EXCLUDED.status,
    incident_type = EXCLUDED.incident_type,
    priority = EXCLUDED.priority,
    description = EXCLUDED.description,
    latitude = EXCLUDED.latitude,
    longitude = EXCLUDED.longitude,
    address = EXCLUDED.address,
    location_description = EXCLUDED.location_description,
    updated_at_utc = EXCLUDED.updated_at_utc,
    resolved_at_utc = EXCLUDED.resolved_at_utc,
    cancelled_at_utc = EXCLUDED.cancelled_at_utc,
    closed_at_utc = EXCLUDED.closed_at_utc,
    version = EXCLUDED.version;

-- Requested and accepted are active and each use a different resource. Remaining assignments
-- exercise every historical state and can be selected with repeated status query parameters.
INSERT INTO assignments (id, incident_id, resource_id, requested_by_user_id, status, requested_at_utc, accepted_by_user_id, accepted_at_utc, rejected_by_user_id, rejected_at_utc, cancelled_by_user_id, cancelled_at_utc, completed_by_user_id, completed_at_utc, freed_by_user_id, freed_at_utc, request_note) VALUES
    ('20000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001', 'b0000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', 'requested', '2026-03-01 09:05:00+00', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'Approach from Vesterbro; courtyard access restricted'),
    ('20000000-0000-0000-0000-000000000002', '10000000-0000-0000-0000-000000000002', 'b0000000-0000-0000-0000-000000000003', 'd0000000-0000-0000-0000-000000000001', 'accepted', '2026-03-01 09:15:00+00', 'e0000000-0000-0000-0000-000000000001', '2026-03-01 09:20:00+00', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'Possible leg injury; police controlling traffic'),
    ('20000000-0000-0000-0000-000000000003', '10000000-0000-0000-0000-000000000001', 'b0000000-0000-0000-0000-000000000002', 'd0000000-0000-0000-0000-000000000001', 'rejected', '2026-03-01 09:06:00+00', NULL, NULL, 'e0000000-0000-0000-0000-000000000003', '2026-03-01 09:07:00+00', NULL, NULL, NULL, NULL, NULL, NULL, 'Ladder initially requested but not required'),
    ('20000000-0000-0000-0000-000000000004', '10000000-0000-0000-0000-000000000004', 'b0000000-0000-0000-0000-000000000004', 'd0000000-0000-0000-0000-000000000001', 'cancelled', '2026-02-28 16:02:00+00', NULL, NULL, NULL, NULL, 'd0000000-0000-0000-0000-000000000001', '2026-02-28 16:10:00+00', NULL, NULL, NULL, NULL, 'Cancelled with duplicate incident'),
    ('20000000-0000-0000-0000-000000000005', '10000000-0000-0000-0000-000000000005', 'b0000000-0000-0000-0000-000000000007', 'd0000000-0000-0000-0000-000000000001', 'completed', '2026-02-27 11:05:00+00', 'e0000000-0000-0000-0000-000000000002', '2026-02-27 11:10:00+00', NULL, NULL, NULL, NULL, 'e0000000-0000-0000-0000-000000000002', '2026-02-27 12:25:00+00', NULL, NULL, 'Meet harbour master at west pontoon'),
    ('20000000-0000-0000-0000-000000000006', '10000000-0000-0000-0000-000000000003', 'b0000000-0000-0000-0000-000000000005', 'd0000000-0000-0000-0000-000000000001', 'freed', '2026-02-28 14:05:00+00', 'e0000000-0000-0000-0000-000000000004', '2026-02-28 14:15:00+00', NULL, NULL, NULL, NULL, NULL, NULL, 'd0000000-0000-0000-0000-000000000001', '2026-02-28 15:30:00+00', 'Traffic exclusion around spill')
ON CONFLICT (id) DO UPDATE SET
    incident_id = EXCLUDED.incident_id,
    resource_id = EXCLUDED.resource_id,
    requested_by_user_id = EXCLUDED.requested_by_user_id,
    status = EXCLUDED.status,
    requested_at_utc = EXCLUDED.requested_at_utc,
    accepted_by_user_id = EXCLUDED.accepted_by_user_id,
    accepted_at_utc = EXCLUDED.accepted_at_utc,
    rejected_by_user_id = EXCLUDED.rejected_by_user_id,
    rejected_at_utc = EXCLUDED.rejected_at_utc,
    cancelled_by_user_id = EXCLUDED.cancelled_by_user_id,
    cancelled_at_utc = EXCLUDED.cancelled_at_utc,
    completed_by_user_id = EXCLUDED.completed_by_user_id,
    completed_at_utc = EXCLUDED.completed_at_utc,
    freed_by_user_id = EXCLUDED.freed_by_user_id,
    freed_at_utc = EXCLUDED.freed_at_utc,
    request_note = EXCLUDED.request_note;
