BEGIN;
CREATE TABLE hazard_snapshots (
 feed text NOT NULL CHECK (feed IN ('volcanoes', 'earthquakes', 'ground-movements')),
 data_mode text NOT NULL CHECK (data_mode IN ('live', 'simulation')),
 items jsonb NOT NULL,
 raw jsonb NOT NULL,
 fetched_at timestamptz NOT NULL,
 PRIMARY KEY (feed, data_mode)
);
CREATE TABLE monitoring_detail_audit (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 operator_id uuid NOT NULL,
 family_id uuid NOT NULL,
 scope_filter jsonb NOT NULL,
 allowed boolean NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
COMMIT;
