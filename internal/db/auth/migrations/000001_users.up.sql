BEGIN;

CREATE TABLE users (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    handle            TEXT NOT NULL UNIQUE CHECK(char_length(handle) BETWEEN 3 AND 32),
    email             TEXT NOT NULL UNIQUE CHECK(char_length(handle) <= 254),
    password_hash     TEXT NOT NULL,
    is_verified       BOOLEAN NOT NULL DEFAULT false,
    is_pending_delete BOOLEAN NOT NULL DEFAULT false,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    version           INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX users_email_idx ON users (email);

COMMIT;