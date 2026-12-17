package analytics

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
	"github.com/AdventurerAmer/shortner/logging"
	"github.com/ClickHouse/clickhouse-go/v2"
)

type ClickHouse struct {
	conn  clickhouse.Conn
	cache ports.Cache
	ttl   time.Duration
}

func NewClickHouse(conn clickhouse.Conn, cache ports.Cache, ttl time.Duration) *ClickHouse {
	return &ClickHouse{conn: conn, cache: cache, ttl: ttl}
}

func (c *ClickHouse) Get(ctx context.Context, alias string) (*domain.Analytic, error) {
	dctx, span := telemetry.NewSpan(ctx, "clickHouse analytics store: get")
	defer span.End()

	analytic := domain.Analytic{Alias: alias}
	cacheErr := c.cache.Get(dctx, alias, &analytic)
	if cacheErr == nil {
		return &analytic, nil
	}
	stmt := `SELECT SUM(clicks) As total_clicks 
		     FROM analytics.analytics_view_target
		     WHERE alias = ?
		     GROUP BY (alias)`
	row := c.conn.QueryRow(dctx, stmt, alias)
	if err := row.Scan(&analytic.Clicks); err != nil {
		span.RecordError(err)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("analytic %w", errs.NotFound)
		}
		return nil, err
	}

	if errors.Is(cacheErr, errs.NotFound) {
		if err := c.cache.Put(ctx, alias, analytic, c.ttl); err != nil {
			logger := logging.Get(ctx)
			logger.Error("failed to set cache entry", "key", alias, "error", err)
		}
	}
	return &analytic, nil
}

func (c *ClickHouse) Put(ctx context.Context, eventId, alias string, createdAt time.Time) error {
	dctx, span := telemetry.NewSpan(ctx, "clickHouse analytics store: put")
	defer span.End()

	stmt := `INSERT INTO analytics.analytics VALUES (?, ?, ?)`
	if err := c.conn.Exec(dctx, stmt, eventId, alias, createdAt); err != nil {
		span.RecordError(err)
		return err
	}
	return nil
}
