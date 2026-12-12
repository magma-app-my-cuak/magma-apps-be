INSERT INTO families (id, name) VALUES
    ('00000000-0000-4000-8000-000000000101', 'Keluarga Demo Satu'),
    ('00000000-0000-4000-8000-000000000102', 'Keluarga Demo Dua')
ON CONFLICT (id) DO NOTHING;

INSERT INTO users (id, display_name, phone_e164) VALUES
    ('00000000-0000-4000-8000-000000000001', 'A1', '+12025550101'),
    ('00000000-0000-4000-8000-000000000002', 'A2', '+12025550101'),
    ('00000000-0000-4000-8000-000000000003', 'A3', '+12025550103'),
    ('00000000-0000-4000-8000-000000000004', 'A4', NULL),
    ('00000000-0000-4000-8000-000000000005', 'B1', '+12025550105')
ON CONFLICT (id) DO NOTHING;

INSERT INTO family_members (family_id, user_id, role) VALUES
    ('00000000-0000-4000-8000-000000000101', '00000000-0000-4000-8000-000000000001', 'coordinator'),
    ('00000000-0000-4000-8000-000000000101', '00000000-0000-4000-8000-000000000002', 'member'),
    ('00000000-0000-4000-8000-000000000101', '00000000-0000-4000-8000-000000000005', 'member'),
    ('00000000-0000-4000-8000-000000000102', '00000000-0000-4000-8000-000000000001', 'member'),
    ('00000000-0000-4000-8000-000000000102', '00000000-0000-4000-8000-000000000003', 'coordinator'),
    ('00000000-0000-4000-8000-000000000102', '00000000-0000-4000-8000-000000000004', 'member')
ON CONFLICT (family_id, user_id) DO NOTHING;

INSERT INTO user_consents (user_id, allow_monitoring, allow_sms)
SELECT id, true, phone_e164 IS NOT NULL FROM users WHERE id IN (
    '00000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-000000000002',
    '00000000-0000-4000-8000-000000000003', '00000000-0000-4000-8000-000000000004',
    '00000000-0000-4000-8000-000000000005'
)
ON CONFLICT (user_id) DO NOTHING;

INSERT INTO regions (id, name, level, source, boundary_version, data_mode, boundary) VALUES
    ('demo-city', 'Kabupaten Demo', 'city', 'synthetic', 'demo-v1', 'simulation',
     ST_Multi(ST_MakeEnvelope(112.88, -8.16, 112.98, -8.08, 4326)))
ON CONFLICT (id) DO NOTHING;

INSERT INTO regions (id, parent_id, name, level, source, boundary_version, data_mode, boundary) VALUES
    ('demo-a', 'demo-city', 'Kecamatan Demo A', 'district', 'synthetic', 'demo-v1', 'simulation',
     ST_Multi(ST_MakeEnvelope(112.88, -8.16, 112.93, -8.08, 4326))),
    ('demo-b', 'demo-city', 'Kecamatan Demo B', 'district', 'synthetic', 'demo-v1', 'simulation',
     ST_Multi(ST_MakeEnvelope(112.93, -8.16, 112.98, -8.08, 4326)))
ON CONFLICT (id) DO NOTHING;

INSERT INTO locations (user_id, client_event_id, point, accuracy_m, battery_pct, recorded_at) VALUES
    ('00000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-000000000201', ST_SetSRID(ST_MakePoint(112.90, -8.11), 4326), 15, 86, now() - interval '5 minutes'),
    ('00000000-0000-4000-8000-000000000002', '00000000-0000-4000-8000-000000000202', ST_SetSRID(ST_MakePoint(112.91, -8.13), 4326), 18, 62, now() - interval '5 minutes'),
    ('00000000-0000-4000-8000-000000000003', '00000000-0000-4000-8000-000000000203', ST_SetSRID(ST_MakePoint(112.92, -8.12), 4326), 25, 28, now() - interval '90 minutes'),
    ('00000000-0000-4000-8000-000000000005', '00000000-0000-4000-8000-000000000205', ST_SetSRID(ST_MakePoint(112.96, -8.12), 4326), 12, 73, now() - interval '5 minutes')
ON CONFLICT (user_id, client_event_id) DO NOTHING;

INSERT INTO member_last_location (user_id, client_event_id, point, accuracy_m, battery_pct, recorded_at, received_at)
SELECT user_id, client_event_id, point, accuracy_m, battery_pct, recorded_at, received_at
FROM locations WHERE client_event_id IN (
    '00000000-0000-4000-8000-000000000201', '00000000-0000-4000-8000-000000000202',
    '00000000-0000-4000-8000-000000000203', '00000000-0000-4000-8000-000000000205'
)
ON CONFLICT (user_id) DO NOTHING;

INSERT INTO sos_events (id, family_id, user_id, point) VALUES
    ('00000000-0000-4000-8000-000000000301', '00000000-0000-4000-8000-000000000102',
     '00000000-0000-4000-8000-000000000003', ST_SetSRID(ST_MakePoint(112.92, -8.12), 4326))
ON CONFLICT DO NOTHING;

-- Sprint 3 fixtures are stored separately from upstream snapshots.
INSERT INTO hazard_snapshots (feed, data_mode, items, raw, fetched_at) VALUES
 ('volcanoes', 'simulation', '[{"id":"demo-volcano","title":"Gunung Demo","lat":-8.108,"lng":112.918,"level":2}]', '{}', now()),
 ('earthquakes', 'simulation', '[{"id":"demo-earthquake","title":"Gempa Demo","lat":-8.145,"lng":112.915,"magnitude":4.5,"tsunami":false}]', '{}', now()),
 ('ground-movements', 'simulation', '[{"id":"demo-movement","title":"Gerakan Tanah Demo","lat":null,"lng":null}]', '{}', now())
ON CONFLICT (feed, data_mode) DO NOTHING;
