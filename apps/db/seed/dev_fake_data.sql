-- Dev seed for split responders / vehicles / vehicle_crew.
-- Requires migrations through 000006.

BEGIN;

DELETE FROM vehicle_crew
WHERE vehicle_id::text LIKE 'a0000000-%'
   OR vehicle_id::text LIKE 'c0000000-%'
   OR responder_id::text LIKE 'b0000000-%'
   OR responder_id::text LIKE 'd0000000-%';

DELETE FROM vehicles
WHERE id::text LIKE 'a0000000-%' OR id::text LIKE 'c0000000-%';

DELETE FROM responders
WHERE id::text LIKE 'b0000000-%' OR id::text LIKE 'd0000000-%';

DELETE FROM incidents
WHERE id::text LIKE 'e0000000-%';

INSERT INTO incidents (id, type, status, priority, latitude, longitude, description, version)
VALUES
  ('e0000000-0000-0000-0000-000000000001', 1, 1, 1, 57.048, 9.919, 'Traffic accident downtown', ''),
  ('e0000000-0000-0000-0000-000000000002', 2, 1, 2, 57.052, 9.925, 'Building fire reported', '');

INSERT INTO vehicles (
  id, agency_id, name, brand, age, available, on_incident, current_incident_id,
  latitude, longitude, archived
)
SELECT
  ('a0000000-0000-0000-0000-' || lpad(g::text, 12, '0'))::uuid,
  '11111111-1111-1111-1111-111111111111'::uuid,
  'PAT-' || lpad(g::text, 2, '0'),
  'Toyota',
  (5 + g)::smallint,
  true,
  (g = 1),
  CASE WHEN g = 1 THEN 'e0000000-0000-0000-0000-000000000001'::uuid ELSE NULL END,
  57.04 + g * 0.001,
  9.91 + g * 0.001,
  false
FROM generate_series(1, 8) AS g;

INSERT INTO responders (
  id, agency_id, name, age, rank, available, on_incident, current_incident_id,
  latitude, longitude, archived
)
SELECT
  ('b0000000-0000-0000-0000-' || lpad(g::text, 12, '0'))::uuid,
  '11111111-1111-1111-1111-111111111111'::uuid,
  'Officer-' || lpad(g::text, 2, '0'),
  (25 + g)::smallint,
  CASE WHEN g <= 2 THEN 'sergeant' ELSE 'officer' END,
  (g <= 8),
  (g IN (1, 2)),
  CASE WHEN g IN (1, 2) THEN 'e0000000-0000-0000-0000-000000000001'::uuid ELSE NULL END,
  57.05 + g * 0.0005,
  9.92 + g * 0.0005,
  false
FROM generate_series(1, 10) AS g;

INSERT INTO vehicles (
  id, agency_id, name, brand, age, available, on_incident, current_incident_id,
  latitude, longitude, archived
)
SELECT
  ('c0000000-0000-0000-0000-' || lpad(g::text, 12, '0'))::uuid,
  '22222222-2222-2222-2222-222222222222'::uuid,
  'FIRE-' || lpad(g::text, 2, '0'),
  'Volvo',
  (8 + g)::smallint,
  true,
  (g = 1),
  CASE WHEN g = 1 THEN 'e0000000-0000-0000-0000-000000000002'::uuid ELSE NULL END,
  57.06 + g * 0.001,
  9.93 + g * 0.001,
  false
FROM generate_series(1, 4) AS g;

INSERT INTO responders (
  id, agency_id, name, age, rank, available, on_incident, current_incident_id, archived
)
SELECT
  ('d0000000-0000-0000-0000-' || lpad(g::text, 12, '0'))::uuid,
  '22222222-2222-2222-2222-222222222222'::uuid,
  'Firefighter-' || lpad(g::text, 2, '0'),
  (27 + g)::smallint,
  'firefighter',
  true,
  (g IN (1, 2)),
  CASE WHEN g IN (1, 2) THEN 'e0000000-0000-0000-0000-000000000002'::uuid ELSE NULL END,
  false
FROM generate_series(1, 6) AS g;

INSERT INTO vehicle_crew (vehicle_id, responder_id, is_current) VALUES
  ('a0000000-0000-0000-0000-000000000001', 'b0000000-0000-0000-0000-000000000001', true),
  ('a0000000-0000-0000-0000-000000000001', 'b0000000-0000-0000-0000-000000000002', true),
  ('a0000000-0000-0000-0000-000000000001', 'b0000000-0000-0000-0000-000000000003', false),
  ('a0000000-0000-0000-0000-000000000002', 'b0000000-0000-0000-0000-000000000004', true),
  ('a0000000-0000-0000-0000-000000000002', 'b0000000-0000-0000-0000-000000000005', false),
  ('c0000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', true),
  ('c0000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000002', true),
  ('c0000000-0000-0000-0000-000000000002', 'd0000000-0000-0000-0000-000000000003', false);

COMMIT;

SELECT 'responders' AS kind, count(*) FROM responders
UNION ALL SELECT 'vehicles', count(*) FROM vehicles
UNION ALL SELECT 'vehicle_crew', count(*) FROM vehicle_crew
UNION ALL SELECT 'incidents', count(*) FROM incidents WHERE id::text LIKE 'e0000000-%';
