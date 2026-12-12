BEGIN;
DROP TABLE audit_events;
DROP TABLE outbox_events;
DROP TABLE broadcast_recipients;
DROP TABLE broadcast_idempotency;
DROP TABLE broadcast_batches;
DROP TABLE broadcast_previews;
COMMIT;
