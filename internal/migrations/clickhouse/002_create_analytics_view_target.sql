CREATE TABLE IF NOT EXISTS default.analytics_view_target (
	alias String,
	clicks UInt64
) ENGINE = AggregatingMergeTree()
ORDER BY (alias);
