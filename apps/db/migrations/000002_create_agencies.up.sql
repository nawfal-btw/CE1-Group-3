-- Agencies: police / fire / health.
-- Responders and vehicles reference agencies.id.
CREATE TABLE agencies (
    id             uuid PRIMARY KEY,
    kind           smallint NOT NULL,
    name           text NOT NULL,
    created_at_utc timestamptz,
    updated_at_utc timestamptz,

    CONSTRAINT agencies_kind_check CHECK (kind IN (1, 2, 3))
);

-- 1 = police, 2 = fire, 3 = health (local/dev seed ids)
INSERT INTO agencies (id, kind, name, created_at_utc, updated_at_utc) VALUES
    ('11111111-1111-1111-1111-111111111111', 1, 'Police', NOW(), NOW()),
    ('22222222-2222-2222-2222-222222222222', 2, 'Fire',   NOW(), NOW()),
    ('33333333-3333-3333-3333-333333333333', 3, 'Health', NOW(), NOW());
