BEGIN;

CREATE TABLE outbox (
    id            uuid        PRIMARY KEY  DEFAULT uuidv7(),
    user_id       uuid        NOT NULL,
    type          text        NOT NULL,
    payload       bytea       NOT NULL,
    created_at    timestamptz NOT NULL     DEFAULT now(),
    trace_context jsonb       NOT NULL     DEFAULT '{}',
    published_at  timestamptz
);

CREATE INDEX outbox_waiting_idx ON outbox (id) WHERE published_at IS NULL;

COMMIT;