BEGIN;

CREATE EXTENSION IF NOT EXISTS postgis;

CREATE TABLE regions (
    id text PRIMARY KEY,
    parent_id text REFERENCES regions (id),
    name text NOT NULL,
    level text NOT NULL CHECK (level IN ('city', 'district')),
    source text NOT NULL,
    boundary_version text NOT NULL,
    data_mode text NOT NULL CHECK (data_mode IN ('live', 'simulation')),
    boundary geometry(MultiPolygon, 4326) NOT NULL CHECK (ST_IsValid(boundary)),
    CHECK ((level = 'city' AND parent_id IS NULL) OR (level = 'district' AND parent_id IS NOT NULL))
);

CREATE INDEX regions_boundary_idx ON regions USING gist (boundary);
CREATE INDEX regions_parent_id_idx ON regions (parent_id);

CREATE TABLE operator_region_scopes (
    operator_id uuid NOT NULL REFERENCES operator_accounts (id) ON DELETE CASCADE,
    region_id text NOT NULL REFERENCES regions (id) ON DELETE CASCADE,
    PRIMARY KEY (operator_id, region_id)
);

CREATE TABLE locations (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    client_event_id uuid NOT NULL,
    point geometry(Point, 4326) NOT NULL,
    accuracy_m double precision NOT NULL CHECK (accuracy_m >= 0 AND accuracy_m < 'Infinity'::float8),
    battery_pct smallint CHECK (battery_pct BETWEEN 0 AND 100),
    recorded_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, client_event_id)
);

CREATE INDEX locations_recorded_at_idx ON locations (recorded_at);

CREATE TABLE member_last_location (
    user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    client_event_id uuid NOT NULL,
    point geometry(Point, 4326) NOT NULL,
    accuracy_m double precision NOT NULL CHECK (accuracy_m >= 0 AND accuracy_m < 'Infinity'::float8),
    battery_pct smallint CHECK (battery_pct BETWEEN 0 AND 100),
    recorded_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL
);

CREATE INDEX member_last_location_point_idx ON member_last_location USING gist (point);
CREATE INDEX member_last_location_geography_idx ON member_last_location USING gist ((point::geography));

CREATE TABLE checkins (
    id uuid PRIMARY KEY,
    family_id uuid NOT NULL REFERENCES families (id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    message text CHECK (char_length(message) <= 140),
    point geometry(Point, 4326),
    context_id text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX checkins_family_user_created_idx ON checkins (family_id, user_id, created_at DESC);

CREATE TABLE sos_events (
    id uuid PRIMARY KEY,
    family_id uuid NOT NULL REFERENCES families (id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    point geometry(Point, 4326),
    created_at timestamptz NOT NULL DEFAULT now(),
    resolved_at timestamptz CHECK (resolved_at >= created_at)
);

CREATE UNIQUE INDEX sos_events_active_member_idx ON sos_events (family_id, user_id) WHERE resolved_at IS NULL;

COMMIT;
