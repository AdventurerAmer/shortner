
CREATE MATERIALIZED VIEW IF NOT EXISTS analytics_view 
TO analytics_view_target AS 
SELECT  
	alias,
	count() AS clicks
FROM analytics
GROUP BY (alias);