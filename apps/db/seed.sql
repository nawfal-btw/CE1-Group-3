-- Development data: agencies and resources with fixed IDs, so the web app can offer them
-- (see SEED_RESOURCES in web/src/pages/IncidentPage.jsx) and tests can refer to them.
--
-- NOT a migration: it only inserts example rows into a local database. Run it after the
-- migrations, from the apps/ folder:
--   docker compose exec -T db psql -U anakin -d death-star < db/seed.sql
--
-- Safe to run again: ON CONFLICT DO NOTHING skips rows that already exist.

INSERT INTO agencies (id, canon_id, name, agency_type) VALUES
    ('a0000000-0000-0000-0000-000000000001', 'dk-fire-aalborg',  'Fire Aalborg',         'fire'),
    ('a0000000-0000-0000-0000-000000000002', 'dk-ems-nord',      'Region Nord EMS',      'ems'),
    ('a0000000-0000-0000-0000-000000000003', 'dk-police-nordjy', 'North Jutland Police', 'police')
ON CONFLICT (id) DO NOTHING;

INSERT INTO resources (id, agency_id, name, type_canon, home_latitude, home_longitude) VALUES
    ('b0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000001', 'Fire Engine 1', 'fire_engine', 57.0488, 9.9217),
    ('b0000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000001', 'Fire Engine 2', 'fire_engine', 57.0488, 9.9217),
    ('b0000000-0000-0000-0000-000000000003', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 12',  'ambulance',   57.0430, 9.9500),
    ('b0000000-0000-0000-0000-000000000004', 'a0000000-0000-0000-0000-000000000002', 'Ambulance 14',  'ambulance',   57.0430, 9.9500),
    ('b0000000-0000-0000-0000-000000000005', 'a0000000-0000-0000-0000-000000000003', 'Patrol Car 7',  'police_car',  57.0460, 9.9190)
ON CONFLICT (id) DO NOTHING;

-- A dispatch centre and the two development users offered on the login page
-- (see DEV_USERS in internal/transport/http/dev_auth.go and web/src/pages/LoginPage.jsx).
INSERT INTO agencies (id, canon_id, name, agency_type) VALUES
    ('a0000000-0000-0000-0000-000000000004', 'dk-dispatch-aalborg', 'Aalborg Dispatch Centre', 'dispatch')
ON CONFLICT (id) DO NOTHING;

INSERT INTO users (id, agency_id, name, email) VALUES
    ('d0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000004', 'Dana Dispatcher', 'dana@dispatch.example'),
    ('e0000000-0000-0000-0000-000000000001', 'a0000000-0000-0000-0000-000000000002', 'Oliver Operator', 'oliver@ems.example')
ON CONFLICT (id) DO NOTHING;
