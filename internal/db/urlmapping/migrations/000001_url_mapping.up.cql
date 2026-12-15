CREATE TABLE IF NOT EXISTS shortner.url_mappings (
  alias text PRIMARY KEY,
  user_id  UUID,
  long_url text,
  created_at TIMESTAMP
);