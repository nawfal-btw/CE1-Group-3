-- PoC database bootstrap and local development fixtures. The file is intended
-- to run once when the PostgreSQL data volume is initialized.

-- This file is the complete fresh-database bootstrap for the PoC. PostgreSQL
-- executes it once when the data volume is initialized.
CREATE TYPE incident_status AS ENUM ('open', 'in_progress', 'resolved', 'cancelled', 'closed');
CREATE TYPE assignment_status AS ENUM ('requested', 'accepted', 'rejected', 'cancelled', 'completed', 'freed');

-- ============================================================================
-- New catalogue objects for incident and resource typing (MVP).
-- Contains ONLY the new type, the two new tables and their rows.
-- Changes to the existing tables (incidents, resources) and the removal of
-- incident_options are described in instrucciones_ia_codigo.md.
--
-- Place this block in apps/db/seed.sql BEFORE "CREATE TABLE resources" and
-- "CREATE TABLE incidents", because those tables will reference it.
-- Tested on PostgreSQL 16.
--
--   incident_priority  ENUM   4 ordered values
--   incident_types     table  7 + 13 + 20 rows (CAP / EMSI-style / EIDO)
--   resource_types     table  5 + 9 + 16 rows  (NIMS category / group / type)
-- ============================================================================

-- ---------------------------------------------------------------------------
-- 1) Priority: short, fixed, ordered list -> ENUM, no table.
--    Declaration order = sort order: ORDER BY priority DESC puts critical first.
-- ---------------------------------------------------------------------------
CREATE TYPE incident_priority AS ENUM ('low', 'medium', 'high', 'critical');

-- ---------------------------------------------------------------------------
-- 2) Incident type catalogue: one self-referencing table, 3 levels.
--    Level 1 = OASIS CAP 1.2 category; codes in the hierarchical slash style
--    of EMSI (ISO/TR 22351); every level-3 type maps to a value of the NENA
--    EIDO "Incident Type - Common" registry (values from APCO ANS 2.103.2-2019)
--    and carries the default priority suggested to the call-taker.
-- ---------------------------------------------------------------------------
CREATE TABLE incident_types (
    code              text PRIMARY KEY,                 -- e.g. 'FIR/STR/BLD'
    level             smallint NOT NULL CHECK (level BETWEEN 1 AND 3),
    parent_code       text,
    parent_level      smallint GENERATED ALWAYS AS (NULLIF(level - 1, 0)) STORED,
    name              text NOT NULL,                    -- label shown in the UI
    description       text,
    cap_category      text,                             -- level 1 only
    eido_common_code  text,                             -- level 3 only
    default_priority  incident_priority,                -- level 3 only, suggestion for the call-taker
    is_active         boolean NOT NULL DEFAULT true,    -- retire a type without deleting history
    sort_order        smallint NOT NULL DEFAULT 0,
    CONSTRAINT incident_types_code_level_uq UNIQUE (code, level),
    -- the parent must exist and sit exactly one level above
    CONSTRAINT incident_types_parent_fk FOREIGN KEY (parent_code, parent_level)
        REFERENCES incident_types (code, level),
    CONSTRAINT incident_types_root_has_no_parent CHECK ((level = 1) = (parent_code IS NULL)),
    CONSTRAINT incident_types_cap_only_root CHECK ((level = 1) = (cap_category IS NOT NULL)),
    CONSTRAINT incident_types_leaf_fields CHECK (
        (level = 3) = (eido_common_code IS NOT NULL AND default_priority IS NOT NULL)),
    CONSTRAINT incident_types_cap_values CHECK (cap_category IS NULL OR cap_category IN
        ('Geo','Met','Safety','Security','Rescue','Fire','Health','Env','Transport','Infra','CBRNE','Other'))
);

CREATE INDEX incident_types_parent_idx ON incident_types (parent_code);


-- level 1 (CAP categories)
INSERT INTO incident_types (code, level, parent_code, name, description, cap_category, sort_order) VALUES
    ('FIR', 1, NULL, 'Fire',                 'Fire suppression and fire alarms',                         'Fire',      1),
    ('MED', 1, NULL, 'Medical',              'Acute illness and injury needing EMS',                      'Health',    2),
    ('TRP', 1, NULL, 'Traffic and transport','Road, rail and air accidents',                              'Transport', 3),
    ('RES', 1, NULL, 'Rescue',               'Water and technical rescue',                                'Rescue',    4),
    ('HAZ', 1, NULL, 'Hazardous materials',  'Chemical releases, gas leaks and explosions',               'CBRNE',     5),
    ('SEC', 1, NULL, 'Public safety',        'Violence, threats and searches handled by police',          'Security',  6),
    ('NAT', 1, NULL, 'Natural hazards',      'Weather-related events',                                    'Met',       7);

-- level 2 (subcategories)
INSERT INTO incident_types (code, level, parent_code, name, sort_order) VALUES
    ('FIR/STR', 2, 'FIR', 'Structure',       1),
    ('FIR/OUT', 2, 'FIR', 'Outdoor',         2),
    ('MED/ILL', 2, 'MED', 'Acute illness',   1),
    ('MED/INJ', 2, 'MED', 'Injury',          2),
    ('TRP/ROD', 2, 'TRP', 'Road',            1),
    ('TRP/RAI', 2, 'TRP', 'Rail and air',    2),
    ('RES/WAT', 2, 'RES', 'Water',           1),
    ('RES/TEC', 2, 'RES', 'Technical',       2),
    ('HAZ/REL', 2, 'HAZ', 'Release',         1),
    ('HAZ/EXP', 2, 'HAZ', 'Explosion',       2),
    ('SEC/VIO', 2, 'SEC', 'Violence',        1),
    ('SEC/SRC', 2, 'SEC', 'Search',          2),
    ('NAT/MET', 2, 'NAT', 'Meteorological',  1);

-- level 3 (the 20 incident types an incident can have)
INSERT INTO incident_types (code, level, parent_code, name, description, eido_common_code, default_priority, sort_order) VALUES
    ('FIR/STR/BLD', 3, 'FIR/STR', 'Building fire',                  'Fire in a house, apartment or other building',                  'FSTRU',    'critical', 1),
    ('FIR/STR/ALR', 3, 'FIR/STR', 'Automatic fire alarm',           'Fire alarm activated, no confirmed fire',                       'ALRF',     'medium',   2),
    ('FIR/OUT/VEH', 3, 'FIR/OUT', 'Vehicle fire',                   'Car, bus, truck or other vehicle on fire',                      'FVEH',     'high',     1),
    ('FIR/OUT/VEG', 3, 'FIR/OUT', 'Vegetation fire',                'Grass, brush or forest fire without structural exposure',       'FBRUSH',   'medium',   2),
    ('MED/ILL/CAR', 3, 'MED/ILL', 'Cardiac arrest or chest pain',   'Suspected cardiac event',                                       'CARDIAC',  'critical', 1),
    ('MED/ILL/BRE', 3, 'MED/ILL', 'Breathing problems',             'Difficulty breathing or respiratory distress',                  'RESP',     'high',     2),
    ('MED/ILL/UNC', 3, 'MED/ILL', 'Unconscious person',             'Unconscious or unresponsive person',                            'PERUNCON', 'critical', 3),
    ('MED/INJ/TRA', 3, 'MED/INJ', 'Traumatic injury',               'Injury from a fall, blow or similar, outside traffic',          'TRAUMA',   'medium',   1),
    ('TRP/ROD/INJ', 3, 'TRP/ROD', 'Road collision with injuries',   'Collision involving vehicles, cyclists or pedestrians',         'MVAINJY',  'high',     1),
    ('TRP/ROD/ENT', 3, 'TRP/ROD', 'Road collision with entrapment', 'Persons trapped, extrication required',                         'XTRICATE', 'critical', 2),
    ('TRP/RAI/ACC', 3, 'TRP/RAI', 'Rail or aircraft accident',      'Derailment, train collision or aircraft accident',              'NCRTRANS', 'critical', 1),
    ('RES/WAT/RES', 3, 'RES/WAT', 'Water rescue',                   'Person in water or vessel in distress',                         'WATER',    'critical', 1),
    ('RES/TEC/COL', 3, 'RES/TEC', 'Building collapse',              'Collapsed structure, technical rescue',                         'BLDCLPSE', 'critical', 1),
    ('HAZ/REL/MAT', 3, 'HAZ/REL', 'Hazardous material release',     'Chemical, fuel or other hazardous substance spill or leak',     'HAZMAT',   'high',     1),
    ('HAZ/REL/GAS', 3, 'HAZ/REL', 'Gas leak',                       'Natural gas, propane or carbon monoxide leak',                  'GASLEAK',  'high',     2),
    ('HAZ/EXP/EXP', 3, 'HAZ/EXP', 'Explosion',                      'Explosion of any origin',                                       'EXPLOS',   'critical', 1),
    ('SEC/VIO/ASL', 3, 'SEC/VIO', 'Assault',                        'Physical assault with or without injury',                       'ASSAULT',  'high',     1),
    ('SEC/VIO/ARM', 3, 'SEC/VIO', 'Armed threat or shooting',       'Shooting, stabbing or active armed attacker',                   'ACTSHOOT', 'critical', 2),
    ('SEC/SRC/MIS', 3, 'SEC/SRC', 'Missing person',                 'Search for a missing or vulnerable person',                     'PERMISS',  'medium',   1),
    ('NAT/MET/STM', 3, 'NAT/MET', 'Severe weather or flooding',     'Storm damage, cloudburst or flooding',                          'HAZ',      'high',     1);


-- ---------------------------------------------------------------------------
-- 3) Resource type catalogue: same 3-level design as incident_types.
--    Grounding: NIMS resource typing describes a resource by its Category
--    (the function it serves: firefighting, medical, law enforcement, ...)
--    and a Type (capability) (FEMA, NIMS Guideline for Resource Management
--    Preparedness). EIDO requires every Emergency Resource to carry a type
--    from its common registry (emergencyResourceTypeCommonRegistryText,
--    NENA-STA-021.1, Table 3-11, pp. 79-83); eido_resource_type holds it.
--    No exact EIDO value exists for a mobile ICU (mapped to GroundALSAmbulance)
--    or a police dog unit (mapped to PatrolUnit; EIDO has DrugK9 as attribute).
--    Level 1 = NIMS category, level 2 = functional group, level 3 = the type
--    a resource has. Codes use the same slash style as incident_types.
-- ---------------------------------------------------------------------------
CREATE TABLE resource_types (
    code              text PRIMARY KEY,                 -- e.g. 'FIR/SUP/ENG'
    level             smallint NOT NULL CHECK (level BETWEEN 1 AND 3),
    parent_code       text,
    parent_level      smallint GENERATED ALWAYS AS (NULLIF(level - 1, 0)) STORED,
    name              text NOT NULL,
    description       text,
    agency_type       text,                             -- level 1 only: agency kind that usually owns it (NULL = any)
    eido_resource_type text,                            -- level 3 only: EIDO EmergencyResourceType-Common value
    is_active         boolean NOT NULL DEFAULT true,
    sort_order        smallint NOT NULL DEFAULT 0,
    CONSTRAINT resource_types_code_level_uq UNIQUE (code, level),
    CONSTRAINT resource_types_parent_fk FOREIGN KEY (parent_code, parent_level)
        REFERENCES resource_types (code, level),
    CONSTRAINT resource_types_root_has_no_parent CHECK ((level = 1) = (parent_code IS NULL)),
    CONSTRAINT resource_types_agency_only_root CHECK (agency_type IS NULL OR level = 1),
    CONSTRAINT resource_types_eido_only_leaf CHECK ((level = 3) = (eido_resource_type IS NOT NULL))
);

CREATE INDEX resource_types_parent_idx ON resource_types (parent_code);

-- level 1 (NIMS categories)
INSERT INTO resource_types (code, level, parent_code, name, description, agency_type, sort_order) VALUES
    ('FIR', 1, NULL, 'Firefighting',        'Fire suppression, aerial, hazmat and technical rescue units', 'fire',   1),
    ('MED', 1, NULL, 'Medical',             'Pre-hospital emergency medical units',                         'ems',    2),
    ('LAW', 1, NULL, 'Law enforcement',     'Police units',                                                 'police', 3),
    ('SAR', 1, NULL, 'Search and rescue',   'Maritime and water search and rescue units',                   'rescue', 4),
    ('CMD', 1, NULL, 'Incident management', 'On-scene command and coordination, any agency',                NULL,     5);

-- level 2 (functional groups)
INSERT INTO resource_types (code, level, parent_code, name, sort_order) VALUES
    ('FIR/SUP', 2, 'FIR', 'Suppression',     1),
    ('FIR/AER', 2, 'FIR', 'Aerial',          2),
    ('FIR/SPC', 2, 'FIR', 'Special',         3),
    ('MED/AMB', 2, 'MED', 'Ambulance',       1),
    ('MED/RRV', 2, 'MED', 'Rapid response',  2),
    ('LAW/PAT', 2, 'LAW', 'Patrol',          1),
    ('LAW/SPC', 2, 'LAW', 'Special',         2),
    ('SAR/WAT', 2, 'SAR', 'Water',           1),
    ('CMD/COM', 2, 'CMD', 'Command',         1);

-- level 3 (the 16 types a resource can have)
INSERT INTO resource_types (code, level, parent_code, name, description, eido_resource_type, sort_order) VALUES
    ('FIR/SUP/ENG', 3, 'FIR/SUP', 'Fire engine',                 'Pumper with crew, water and hoses',                 'StructureFireEngineType1',  1),
    ('FIR/SUP/TNK', 3, 'FIR/SUP', 'Water tanker',                'Water supply for areas without hydrants',           'FireWaterTender',           2),
    ('FIR/AER/LAD', 3, 'FIR/AER', 'Aerial ladder truck',         'Turntable ladder or aerial platform',               'FireTruckLadder',           1),
    ('FIR/SPC/HAZ', 3, 'FIR/SPC', 'Hazmat unit',                 'Chemical protection and decontamination',           'HazMatTeam',                1),
    ('FIR/SPC/TEC', 3, 'FIR/SPC', 'Technical rescue unit',       'Extrication, collapse and heavy rescue equipment',  'HeavyRescue',               2),
    ('MED/AMB/EMG', 3, 'MED/AMB', 'Emergency ambulance',         'Ambulance for emergency calls',                     'GroundALSAmbulance',        1),
    ('MED/AMB/ICU', 3, 'MED/AMB', 'Mobile intensive care unit',  'Ambulance with intensive care capability',          'GroundALSAmbulance',        2),
    ('MED/AMB/PTS', 3, 'MED/AMB', 'Patient transport',           'Non-emergency patient transport',                   'GroundBLSAmbulance',        3),
    ('MED/RRV/CAR', 3, 'MED/RRV', 'Rapid response car',          'Paramedic or doctor car, no patient transport',     'RapidResponseSpecialist',   1),
    ('MED/RRV/HEL', 3, 'MED/RRV', 'Medical helicopter',          'Helicopter emergency medical service',              'AirAmbulanceRotaryWing',    2),
    ('LAW/PAT/CAR', 3, 'LAW/PAT', 'Patrol car',                  'Police patrol unit',                                'PatrolUnit',                1),
    ('LAW/SPC/K9',  3, 'LAW/SPC', 'Dog unit',                    'Police dog handler and dog (K9)',                   'PatrolUnit',                1),
    ('LAW/SPC/TAC', 3, 'LAW/SPC', 'Tactical unit',               'Armed response or tactical team',                   'SWAT',                      2),
    ('SAR/WAT/BOT', 3, 'SAR/WAT', 'Rescue boat',                 'Rescue vessel with crew',                           'WaterRescueTeam',           1),
    ('SAR/WAT/DIV', 3, 'SAR/WAT', 'Dive team',                   'Rescue divers',                                     'DiveTeam',                  2),
    ('CMD/COM/VEH', 3, 'CMD/COM', 'Command vehicle',             'Mobile command post for on-scene coordination',     'MobileCommunicationCenter', 1);


CREATE TABLE agencies (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    description text,
    -- same values as resource_types.agency_type, plus 'dispatch' (the call centre owns no resources)
    agency_type text NOT NULL CHECK (agency_type IN ('fire', 'ems', 'police', 'rescue', 'dispatch')),
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    updated_at_utc timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id uuid PRIMARY KEY,
    agency_id uuid NOT NULL REFERENCES agencies (id),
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
    canonical_type_level smallint NOT NULL DEFAULT 3 CHECK (canonical_type_level = 3),
    is_available boolean NOT NULL DEFAULT true,
    is_operational boolean NOT NULL DEFAULT true,
    manned_by_user_id uuid REFERENCES users (id),
    attributes jsonb,
    terminal_secret text,
    archived_at_utc timestamptz,
    created_at_utc timestamptz NOT NULL DEFAULT now(),
    updated_at_utc timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT resources_type_fk FOREIGN KEY (canonical_type, canonical_type_level)
        REFERENCES resource_types (code, level),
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
    incident_type_level smallint NOT NULL DEFAULT 3 CHECK (incident_type_level = 3),
    priority incident_priority NOT NULL,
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
    CONSTRAINT incidents_gis_pair CHECK ((latitude IS NULL) = (longitude IS NULL)),
    CONSTRAINT incidents_type_fk FOREIGN KEY (incident_type, incident_type_level)
        REFERENCES incident_types (code, level)
);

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

-- Append-only history of every change made through the API (FR-4.4). The repository writes one
-- row in the same transaction as the change it describes; rows are never updated or deleted.
-- changes holds the touched fields as {"field": {"from": old, "to": new}}.
CREATE TABLE audit_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type text NOT NULL CHECK (entity_type IN ('incident', 'assignment', 'resource', 'operator', 'agency')),
    entity_id uuid NOT NULL,
    incident_id uuid REFERENCES incidents (id),   -- set for incident and assignment events
    agency_id uuid REFERENCES agencies (id),      -- set for resource, operator and agency events
    actor_user_id uuid REFERENCES users (id),     -- NULL when the actor is unknown
    action text NOT NULL,
    changes jsonb NOT NULL DEFAULT '{}',
    occurred_at_utc timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX audit_events_incident_idx ON audit_events (incident_id, occurred_at_utc) WHERE incident_id IS NOT NULL;
CREATE INDEX audit_events_agency_idx ON audit_events (agency_id, occurred_at_utc) WHERE agency_id IS NOT NULL;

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
INSERT INTO users (id, agency_id, name, role, archived_at_utc, created_at_utc, updated_at_utc) VALUES
    ('d0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'Dana Dispatcher', 'dispatcher', NULL, '2026-01-02 08:00:00+00', '2026-01-02 08:00:00+00'),
    ('e0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000002', 'Oliver Responder', 'responder', NULL, '2026-01-02 08:05:00+00', '2026-01-02 08:05:00+00'),
    ('f0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'Casey Calltaker', 'call_taker', NULL, '2026-01-02 08:10:00+00', '2026-01-02 08:10:00+00'),
    ('c0000000-0000-0000-0000-000000000010', 'a0000000-0000-0000-0000-000000000001', 'Sam Site Administrator', 'site_administrator', NULL, '2026-01-02 08:15:00+00', '2026-01-02 08:15:00+00'),
    ('d0000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000004', 'Morgan Dispatcher', 'dispatcher', NULL, '2026-01-02 08:20:00+00', '2026-01-02 08:20:00+00'),
    ('d0000000-0000-0000-0000-000000000003', 'a0000000-0000-0000-0000-000000000002', 'Emil EMS Dispatcher', 'dispatcher', NULL, '2026-01-02 08:25:00+00', '2026-01-02 08:25:00+00'),
    ('d0000000-0000-0000-0000-000000000004', 'a0000000-0000-0000-0000-000000000005', 'Sofie Skagen Dispatcher', 'dispatcher', NULL, '2026-01-02 08:30:00+00', '2026-01-02 08:30:00+00'),
    ('e0000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000002', 'Freja Paramedic', 'responder', NULL, '2026-01-02 08:35:00+00', '2026-01-02 08:35:00+00'),
    ('e0000000-0000-0000-0000-000000000003', 'a0000000-0000-0000-0000-000000000001', 'Lucas Firefighter', 'responder', NULL, '2026-01-02 08:40:00+00', '2026-01-02 08:40:00+00'),
    ('e0000000-0000-0000-0000-000000000004', 'a0000000-0000-0000-0000-000000000003', 'Nora Retired Officer', 'responder', '2026-02-01 12:00:00+00', '2026-01-02 08:45:00+00', '2026-02-01 12:00:00+00')
ON CONFLICT (id) DO UPDATE SET
    agency_id = EXCLUDED.agency_id,
    name = EXCLUDED.name,
    role = EXCLUDED.role,
    archived_at_utc = EXCLUDED.archived_at_utc,
    updated_at_utc = EXCLUDED.updated_at_utc;

-- Resources cover available, unavailable, unmanned, nonoperational, and archived records.
INSERT INTO resources (id, agency_id, display_name, canonical_type, is_available, is_operational, manned_by_user_id, attributes, terminal_secret, archived_at_utc, created_at_utc, updated_at_utc) VALUES
    ('b0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000001', 'Engine A1', 'FIR/SUP/ENG', false, true, 'e0000000-0000-0000-0000-000000000003', '{"radioCallsign":"ENGINE-A1","waterLitres":3000}', 'engine-a1-demo-secret', NULL, '2026-01-03 08:00:00+00', '2026-03-01 10:00:00+00'),
    ('b0000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000001', 'Ladder A2', 'FIR/AER/LAD', true, true, NULL, '{"radioCallsign":"LADDER-A2","ladderMetres":32}', 'ladder-a2-demo-secret', NULL, '2026-01-03 08:05:00+00', '2026-01-03 08:05:00+00'),
    ('b0000000-0000-0000-0000-000000000003', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 12', 'MED/AMB/EMG', false, true, 'e0000000-0000-0000-0000-000000000001', '{"radioCallsign":"AMB-12","advancedLifeSupport":true}', 'ambulance-12-demo-secret', NULL, '2026-01-03 08:10:00+00', '2026-03-01 10:05:00+00'),
    ('b0000000-0000-0000-0000-000000000004', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 14', 'MED/AMB/EMG', true, false, NULL, '{"radioCallsign":"AMB-14","maintenanceReason":"oxygen system inspection"}', 'ambulance-14-demo-secret', NULL, '2026-01-03 08:15:00+00', '2026-02-20 09:00:00+00'),
    ('b0000000-0000-0000-0000-000000000005', 'a0000000-0000-0000-0000-000000000003', 'Patrol Car 7', 'LAW/PAT/CAR', true, true, NULL, '{"radioCallsign":"PATROL-7"}', 'patrol-7-demo-secret', NULL, '2026-01-03 08:20:00+00', '2026-01-03 08:20:00+00'),
    ('b0000000-0000-0000-0000-000000000006', 'a0000000-0000-0000-0000-000000000001', 'Retired Tanker 3', 'FIR/SUP/TNK', true, false, NULL, NULL, 'tanker-3-demo-secret', '2026-02-15 12:00:00+00', '2026-01-03 08:25:00+00', '2026-02-15 12:00:00+00'),
    ('b0000000-0000-0000-0000-000000000007', 'a0000000-0000-0000-0000-000000000002', 'Rapid Response 2', 'MED/RRV/CAR', true, true, 'e0000000-0000-0000-0000-000000000002', '{"radioCallsign":"RR-2","doctorOnBoard":true}', 'rapid-response-2-demo-secret', NULL, '2026-01-03 08:30:00+00', '2026-01-03 08:30:00+00'),
    ('b0000000-0000-0000-0000-000000000008', 'a0000000-0000-0000-0000-000000000005', 'Skagen Rescue Boat', 'SAR/WAT/BOT', true, true, NULL, '{"radioCallsign":"SKAGEN-BOAT","capacity":8}', 'skagen-boat-demo-secret', NULL, '2026-01-03 08:35:00+00', '2026-01-03 08:35:00+00')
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
INSERT INTO users (id, agency_id, name, role, archived_at_utc, created_at_utc, updated_at_utc) VALUES
    ('e0000000-0000-0000-0000-000000000010', 'a0000000-0000-0000-0000-000000000001', 'Mads Firefighter', 'responder', NULL, '2026-01-04 08:00:00+00', '2026-01-04 08:00:00+00'),
    ('e0000000-0000-0000-0000-000000000011', 'a0000000-0000-0000-0000-000000000001', 'Ida Firefighter', 'responder', NULL, '2026-01-04 08:01:00+00', '2026-01-04 08:01:00+00'),
    ('e0000000-0000-0000-0000-000000000012', 'a0000000-0000-0000-0000-000000000001', 'Jonas Firefighter', 'responder', NULL, '2026-01-04 08:02:00+00', '2026-01-04 08:02:00+00'),
    ('e0000000-0000-0000-0000-000000000013', 'a0000000-0000-0000-0000-000000000001', 'Clara Hazmat Technician', 'responder', NULL, '2026-01-04 08:03:00+00', '2026-01-04 08:03:00+00'),
    ('e0000000-0000-0000-0000-000000000014', 'a0000000-0000-0000-0000-000000000001', 'Victor Station Officer', 'responder', NULL, '2026-01-04 08:04:00+00', '2026-01-04 08:04:00+00'),
    ('e0000000-0000-0000-0000-000000000015', 'a0000000-0000-0000-0000-000000000002', 'Astrid Paramedic', 'responder', NULL, '2026-01-04 08:05:00+00', '2026-01-04 08:05:00+00'),
    ('e0000000-0000-0000-0000-000000000016', 'a0000000-0000-0000-0000-000000000002', 'William Paramedic', 'responder', NULL, '2026-01-04 08:06:00+00', '2026-01-04 08:06:00+00'),
    ('e0000000-0000-0000-0000-000000000017', 'a0000000-0000-0000-0000-000000000002', 'Karla Emergency Doctor', 'responder', NULL, '2026-01-04 08:07:00+00', '2026-01-04 08:07:00+00'),
    ('e0000000-0000-0000-0000-000000000018', 'a0000000-0000-0000-0000-000000000002', 'Oscar EMT', 'responder', NULL, '2026-01-04 08:08:00+00', '2026-01-04 08:08:00+00'),
    ('e0000000-0000-0000-0000-000000000019', 'a0000000-0000-0000-0000-000000000003', 'Sara Police Officer', 'responder', NULL, '2026-01-04 08:09:00+00', '2026-01-04 08:09:00+00')
ON CONFLICT (id) DO UPDATE SET
    agency_id = EXCLUDED.agency_id,
    name = EXCLUDED.name,
    role = EXCLUDED.role,
    archived_at_utc = EXCLUDED.archived_at_utc,
    updated_at_utc = EXCLUDED.updated_at_utc;

INSERT INTO resources (id, agency_id, display_name, canonical_type, is_available, is_operational, manned_by_user_id, attributes, archived_at_utc, created_at_utc, updated_at_utc) VALUES
    -- Fire Aalborg
    ('b0000000-0000-0000-0000-000000000101', 'a0000000-0000-0000-0000-000000000001', 'Engine A3', 'FIR/SUP/ENG', true, true, 'e0000000-0000-0000-0000-000000000010', '{"radioCallsign":"ENGINE-A3","waterLitres":3000,"crewSeats":6}', NULL, '2026-01-05 08:00:00+00', '2026-01-05 08:00:00+00'),
    ('b0000000-0000-0000-0000-000000000102', 'a0000000-0000-0000-0000-000000000001', 'Engine B1', 'FIR/SUP/ENG', true, true, 'e0000000-0000-0000-0000-000000000011', '{"radioCallsign":"ENGINE-B1","waterLitres":2500,"crewSeats":6}', NULL, '2026-01-05 08:01:00+00', '2026-01-05 08:01:00+00'),
    ('b0000000-0000-0000-0000-000000000103', 'a0000000-0000-0000-0000-000000000001', 'Ladder B2', 'FIR/AER/LAD', true, true, 'e0000000-0000-0000-0000-000000000012', '{"radioCallsign":"LADDER-B2","ladderMetres":42}', NULL, '2026-01-05 08:02:00+00', '2026-01-05 08:02:00+00'),
    ('b0000000-0000-0000-0000-000000000104', 'a0000000-0000-0000-0000-000000000001', 'Hazmat Unit 1', 'FIR/SPC/HAZ', true, true, 'e0000000-0000-0000-0000-000000000013', '{"radioCallsign":"HAZMAT-1","decontaminationTent":true,"gasDetectors":4}', NULL, '2026-01-05 08:03:00+00', '2026-01-05 08:03:00+00'),
    ('b0000000-0000-0000-0000-000000000105', 'a0000000-0000-0000-0000-000000000001', 'Command Car F1', 'CMD/COM/VEH', true, true, 'e0000000-0000-0000-0000-000000000014', '{"radioCallsign":"COMMAND-F1","droneOnBoard":true}', NULL, '2026-01-05 08:04:00+00', '2026-01-05 08:04:00+00'),
    ('b0000000-0000-0000-0000-000000000106', 'a0000000-0000-0000-0000-000000000001', 'Water Tanker 5', 'FIR/SUP/TNK', true, true, NULL, '{"radioCallsign":"TANKER-5","waterLitres":12000}', NULL, '2026-01-05 08:05:00+00', '2026-01-05 08:05:00+00'),
    ('b0000000-0000-0000-0000-000000000107', 'a0000000-0000-0000-0000-000000000001', 'Rescue Unit R1', 'FIR/SPC/TEC', true, false, NULL, '{"radioCallsign":"RESCUE-R1","hydraulicCutters":true,"maintenanceReason":"cutter pump replacement"}', NULL, '2026-01-05 08:06:00+00', '2026-01-05 08:06:00+00'),
    -- Region Nord EMS
    ('b0000000-0000-0000-0000-000000000108', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 21', 'MED/AMB/EMG', true, true, 'e0000000-0000-0000-0000-000000000015', '{"radioCallsign":"AMB-21","advancedLifeSupport":true}', NULL, '2026-01-05 08:07:00+00', '2026-01-05 08:07:00+00'),
    ('b0000000-0000-0000-0000-000000000109', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 22', 'MED/AMB/EMG', true, true, 'e0000000-0000-0000-0000-000000000016', '{"radioCallsign":"AMB-22","advancedLifeSupport":false}', NULL, '2026-01-05 08:08:00+00', '2026-01-05 08:08:00+00'),
    ('b0000000-0000-0000-0000-000000000110', 'a0000000-0000-0000-0000-000000000002', 'Mobile ICU 1', 'MED/AMB/ICU', true, true, 'e0000000-0000-0000-0000-000000000017', '{"radioCallsign":"ICU-1","doctorOnBoard":true,"ventilator":true}', NULL, '2026-01-05 08:09:00+00', '2026-01-05 08:09:00+00'),
    ('b0000000-0000-0000-0000-000000000111', 'a0000000-0000-0000-0000-000000000002', 'Rapid Response 3', 'MED/RRV/CAR', true, true, 'e0000000-0000-0000-0000-000000000018', '{"radioCallsign":"RR-3","doctorOnBoard":false}', NULL, '2026-01-05 08:10:00+00', '2026-01-05 08:10:00+00'),
    ('b0000000-0000-0000-0000-000000000112', 'a0000000-0000-0000-0000-000000000002', 'Patient Transport 4', 'MED/AMB/PTS', true, true, NULL, '{"radioCallsign":"PT-4","wheelchairAccessible":true}', NULL, '2026-01-05 08:11:00+00', '2026-01-05 08:11:00+00'),
    ('b0000000-0000-0000-0000-000000000113', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 23', 'MED/AMB/EMG', true, false, NULL, '{"radioCallsign":"AMB-23","maintenanceReason":"brake service"}', NULL, '2026-01-05 08:12:00+00', '2026-01-05 08:12:00+00'),
    -- North Jutland Police (not visible to the dispatch centre)
    ('b0000000-0000-0000-0000-000000000114', 'a0000000-0000-0000-0000-000000000003', 'Patrol Car 9', 'LAW/PAT/CAR', true, true, 'e0000000-0000-0000-0000-000000000019', '{"radioCallsign":"PATROL-9"}', NULL, '2026-01-05 08:13:00+00', '2026-01-05 08:13:00+00'),
    ('b0000000-0000-0000-0000-000000000115', 'a0000000-0000-0000-0000-000000000003', 'K9 Unit 2', 'LAW/SPC/K9', true, true, NULL, '{"radioCallsign":"K9-2","dogs":1}', NULL, '2026-01-05 08:14:00+00', '2026-01-05 08:14:00+00')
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
    ('10000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'open', 'FIR/STR/BLD', 'critical', 'Smoke visible from a third-floor apartment', 57.0488, 9.9217, '12 Vesterbro, Aalborg', 'Rear courtyard access is narrow', '2026-03-01 09:00:00+00', '2026-03-01 09:00:00+00', NULL, NULL, NULL, 1),
    ('10000000-0000-0000-0000-000000000002', 'd0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'in_progress', 'TRP/ROD/INJ', 'high', 'Cyclist struck by vehicle; conscious but injured', 57.0440, 9.9110, 'Boulevarden and Danmarksgade, Aalborg', 'Patient is on the east pavement', '2026-03-01 09:10:00+00', '2026-03-01 09:25:00+00', NULL, NULL, NULL, 2),
    ('10000000-0000-0000-0000-000000000003', 'd0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'resolved', 'HAZ/REL/MAT', 'medium', 'Small diesel spill contained by fire crew', 57.0600, 9.9300, 'Aalborg Harbour', NULL, '2026-02-28 14:00:00+00', '2026-02-28 15:30:00+00', '2026-02-28 15:30:00+00', NULL, NULL, 3),
    ('10000000-0000-0000-0000-000000000004', 'd0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'cancelled', 'TRP/ROD/INJ', 'low', 'Duplicate report; no collision found', NULL, NULL, 'E45 northbound exit 24', NULL, '2026-02-28 16:00:00+00', '2026-02-28 16:10:00+00', NULL, '2026-02-28 16:10:00+00', NULL, 2),
    ('10000000-0000-0000-0000-000000000005', 'd0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'closed', 'RES/WAT/RES', 'high', 'Kayaker recovered safely', 57.0660, 9.9000, NULL, 'West side of the marina', '2026-02-27 11:00:00+00', '2026-02-27 13:00:00+00', '2026-02-27 12:30:00+00', NULL, '2026-02-27 13:00:00+00', 4),
    ('10000000-0000-0000-0000-000000000006', 'd0000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000004', 'f0000000-0000-0000-0000-000000000001', 'open', 'MED/ILL/UNC', 'medium', 'Welfare check requested by neighbour', NULL, NULL, '4 Kastetvej, Aalborg', NULL, '2026-03-01 09:30:00+00', '2026-03-01 09:30:00+00', NULL, NULL, NULL, 1),
    ('10000000-0000-0000-0000-000000000007', 'd0000000-0000-0000-0000-000000000003', 'a0000000-0000-0000-0000-000000000002', 'f0000000-0000-0000-0000-000000000001', 'open', 'TRP/ROD/ENT', 'high', 'Two-car collision with possible entrapment', 57.0200, 9.9400, 'Hobrovej, Aalborg', NULL, '2026-03-01 09:40:00+00', '2026-03-01 09:40:00+00', NULL, NULL, NULL, 1),
    ('10000000-0000-0000-0000-000000000008', 'd0000000-0000-0000-0000-000000000004', 'a0000000-0000-0000-0000-000000000005', 'd0000000-0000-0000-0000-000000000004', 'open', 'RES/WAT/RES', 'critical', 'Fishing vessel taking on water', 57.7200, 10.5900, 'Skagen Harbour', NULL, '2026-03-01 09:50:00+00', '2026-03-01 09:50:00+00', NULL, NULL, NULL, 1)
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
