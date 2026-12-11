BEGIN;

CREATE TABLE users (
    id uuid PRIMARY KEY,
    firebase_uid text UNIQUE,
    display_name text NOT NULL,
    phone_e164 text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE families (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE family_members (
    family_id uuid NOT NULL REFERENCES families (id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('coordinator', 'member')),
    sharing_mode text NOT NULL DEFAULT 'always' CHECK (sharing_mode IN ('always', 'emergency_only', 'paused')),
    PRIMARY KEY (family_id, user_id)
);

CREATE INDEX family_members_user_id_idx ON family_members (user_id);

CREATE TABLE operator_accounts (
    id uuid PRIMARY KEY,
    username text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE operator_sessions (
    token_hash bytea PRIMARY KEY,
    operator_id uuid NOT NULL REFERENCES operator_accounts (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);

CREATE INDEX operator_sessions_operator_id_idx ON operator_sessions (operator_id);

CREATE TABLE user_consents (
    user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    allow_monitoring boolean NOT NULL DEFAULT false,
    allow_sms boolean NOT NULL DEFAULT false,
    updated_at timestamptz NOT NULL DEFAULT now()
);

COMMIT;
