CREATE TABLE IF NOT EXISTS analytics (
    event_id   String,
    alias      String,                      
    created_at DateTime DEFAULT now(),
) 
ENGINE = ReplacingMergeTree
PRIMARY KEY (event_id, alias)
PARTITION BY toYYYYMM(created_at)
ORDER BY (event_id, alias);

CREATE TABLE IF NOT EXISTS analytics_view_target (
	alias String,
	clicks UInt64
) ENGINE = AggregatingMergeTree()
ORDER BY (alias);

CREATE MATERIALIZED VIEW IF NOT EXISTS analytics_view 
TO analytics_view_target AS 
SELECT  
	alias,
	count() AS clicks
FROM analytics
GROUP BY (alias);
