BEGIN;

CREATE TABLE tokens (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind 		  TEXT NOT NULL,
	user_id 	  TEXT NOT NULL,
    hash   		  bytea NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
	expires_at    TIMESTAMPTZ NOT NULL,
    used_at    	  TIMESTAMPTZ NULL,
    is_revoked    BOOLEAN NOT NULL DEFAULT false
);

COMMIT;