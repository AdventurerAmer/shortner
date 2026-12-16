CREATE TABLE IF NOT EXISTS analytics_view_target (
	alias String,
	clicks UInt64
) ENGINE = AggregatingMergeTree()
ORDER BY (alias);