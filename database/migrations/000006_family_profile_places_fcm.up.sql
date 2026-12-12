BEGIN;

ALTER TABLE users
    ADD COLUMN emergency_contact text CHECK (emergency_contact IS NULL OR char_length(emergency_contact) <= 140),
    ADD COLUMN sharing_mode text NOT NULL DEFAULT 'always' CHECK (sharing_mode IN ('always', 'emergency_only', 'paused'));

ALTER TABLE family_members
    ADD COLUMN joined_at timestamptz NOT NULL DEFAULT now();

ALTER TABLE families
    ADD COLUMN invite_code text DEFAULT upper(substr(translate(md5(random()::text || clock_timestamp()::text), '01', 'GH'), 1, 8)),
    ADD COLUMN invite_expires_at timestamptz,
    ADD COLUMN created_by uuid REFERENCES users (id) ON DELETE SET NULL;

UPDATE families
SET invite_code = upper(substr(translate(md5(id::text || '-' || created_at::text), '01', 'GH'), 1, 8))
WHERE invite_code IS NULL;

ALTER TABLE families
    ALTER COLUMN invite_code SET NOT NULL;

CREATE UNIQUE INDEX families_invite_code_uidx ON families (invite_code);

CREATE TABLE user_devices (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    fcm_token text NOT NULL UNIQUE,
    platform text NOT NULL CHECK (platform IN ('android', 'ios', 'web')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX user_devices_user_id_idx ON user_devices (user_id);

CREATE TABLE family_places (
    id uuid PRIMARY KEY,
    family_id uuid NOT NULL REFERENCES families (id) ON DELETE CASCADE,
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name text NOT NULL CHECK (char_length(trim(name)) BETWEEN 1 AND 120),
    category text NOT NULL CHECK (category IN ('assembly_point', 'home', 'shelter', 'hospital', 'school', 'office', 'parents_house', 'other')),
    address text CHECK (address IS NULL OR char_length(address) <= 255),
    point geometry(Point, 4326) NOT NULL,
    radius_m double precision NOT NULL DEFAULT 100 CHECK (radius_m > 0 AND radius_m <= 50000),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX family_places_family_id_idx ON family_places (family_id, created_at DESC);
CREATE INDEX family_places_point_idx ON family_places USING gist (point);

CREATE TABLE family_pings (
    id uuid PRIMARY KEY,
    family_id uuid NOT NULL REFERENCES families (id) ON DELETE CASCADE,
    sender_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    target_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
    message text CHECK (message IS NULL OR char_length(message) <= 140),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX family_pings_family_created_idx ON family_pings (family_id, created_at DESC);

CREATE TABLE notification_outbox (
    id uuid PRIMARY KEY,
    event_type text NOT NULL CHECK (event_type IN ('sos_started', 'family_ping', 'magma_hazard')),
    family_id uuid REFERENCES families (id) ON DELETE CASCADE,
    actor_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
    payload jsonb NOT NULL,
    lease_until timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    completed_at timestamptz,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX notification_outbox_due_idx ON notification_outbox (lease_until, id) WHERE completed_at IS NULL;

COMMIT;
