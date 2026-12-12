BEGIN;

DROP TABLE IF EXISTS notification_outbox;
DROP TABLE IF EXISTS family_pings;
DROP TABLE IF EXISTS family_places;
DROP TABLE IF EXISTS user_devices;
DROP INDEX IF EXISTS families_invite_code_uidx;

ALTER TABLE families
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS invite_expires_at,
    DROP COLUMN IF EXISTS invite_code;

ALTER TABLE family_members
    DROP COLUMN IF EXISTS joined_at;

ALTER TABLE users
    DROP COLUMN IF EXISTS sharing_mode,
    DROP COLUMN IF EXISTS emergency_contact;

COMMIT;
