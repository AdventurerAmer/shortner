CREATE TABLE IF NOT EXISTS analytics (
    event_id   String,
    alias      String,
    user_id    String,                      
    created_at DateTime DEFAULT now(),
) 
ENGINE = ReplacingMergeTree
PRIMARY KEY (event_id, user_id, alias)
PARTITION BY toYYYYMM(created_at)
ORDER BY (event_id, user_id, alias);
