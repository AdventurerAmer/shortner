DO $$
BEGIN
    CREATE TYPE token_type AS ENUM ('verification', 'passwordReset');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;