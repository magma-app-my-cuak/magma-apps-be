BEGIN;

CREATE TABLE mobile_mutations (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    operation text NOT NULL,
    idempotency_key text NOT NULL,
    request_hash bytea NOT NULL,
    response jsonb,
    PRIMARY KEY (user_id, operation, idempotency_key)
);

COMMIT;
