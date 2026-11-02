CREATE TABLE IF NOT EXISTS shortner.url_mappings (
  alias text PRIMARY KEY,
  long_url text,
  created_at TIMESTAMP,
  user_id  text
);