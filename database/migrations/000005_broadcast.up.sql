BEGIN;

CREATE TABLE broadcast_previews (
 id uuid PRIMARY KEY,
 operator_id uuid NOT NULL REFERENCES operator_accounts(id),
 scope_filter jsonb NOT NULL,
 message text NOT NULL,
 category text NOT NULL,
 selection_hash bytea NOT NULL,
 expires_at timestamptz NOT NULL
);

CREATE TABLE broadcast_batches (
 id uuid PRIMARY KEY,
 preview_id uuid NOT NULL UNIQUE REFERENCES broadcast_previews(id),
 operator_id uuid NOT NULL REFERENCES operator_accounts(id),
 status text NOT NULL CHECK (status IN ('queued','completed','partial','failed','unknown','cancelled')),
 created_at timestamptz NOT NULL DEFAULT now(),
 finished_at timestamptz
);

CREATE TABLE broadcast_idempotency (
 operator_id uuid NOT NULL REFERENCES operator_accounts(id),
 idempotency_key text NOT NULL,
 batch_id uuid NOT NULL REFERENCES broadcast_batches(id),
 PRIMARY KEY (operator_id, idempotency_key)
);

CREATE TABLE broadcast_recipients (
 batch_id uuid NOT NULL REFERENCES broadcast_batches(id),
 phone_hash text NOT NULL,
 masked_phone text NOT NULL,
 approved_users jsonb NOT NULL,
 status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','simulated','failed','unknown','cancelled')),
 PRIMARY KEY (batch_id, phone_hash)
);

CREATE TABLE outbox_events (
 id uuid PRIMARY KEY,
 batch_id uuid NOT NULL UNIQUE REFERENCES broadcast_batches(id),
 lease_until timestamptz NOT NULL DEFAULT now(),
 published_at timestamptz
);

CREATE INDEX outbox_events_due_idx ON outbox_events (lease_until, id) WHERE published_at IS NULL;

CREATE TABLE audit_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 operator_id uuid NOT NULL REFERENCES operator_accounts(id),
 action text NOT NULL CHECK (action IN ('broadcast_preview','broadcast_confirm')),
 resource_id uuid NOT NULL,
 scope_filter jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);

COMMIT;
