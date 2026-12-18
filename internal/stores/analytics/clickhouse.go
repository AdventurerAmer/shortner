package analytics

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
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

func (c *ClickHouse) Get(ctx context.Context, userId, alias string) (*domain.Analytic, error) {
	dctx, span := telemetry.NewSpan(ctx, "clickHouse analytics store: get")
	defer span.End()

	analytic := domain.Analytic{Alias: alias}
	cacheErr := c.cache.Get(dctx, alias, &analytic)
	if cacheErr == nil {
		return &analytic, nil
	}
	stmt := `SELECT COUNT() AS clicks, max(created_at) AS created_at 
		     FROM analytics.analytics
		     WHERE user_id = ? AND alias = ?
		     GROUP BY (user_id, alias)`
	row := c.conn.QueryRow(dctx, stmt, userId, alias)
	if err := row.Scan(&analytic.Clicks, &analytic.CreatedAt); err != nil {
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

func (c *ClickHouse) GetAll(ctx context.Context, userId, cursor string, limit int) (*domain.Page[domain.Analytic], error) {
	dctx, span := telemetry.NewSpan(ctx, "clickHouse analytics store: get all")
	defer span.End()

	cur, err := decodeCursor(cursor)
	if err != nil {
		return nil, fmt.Errorf("decode cursor: %w", err)
	}

	stmt := `SELECT alias, COUNT(*) AS clicks, min(created_at) AS created_at
			 FROM analytics.analytics
			 WHERE user_id = $1 AND ($2 == '' OR alias < $2)
			 GROUP BY (alias)
			 ORDER BY created_at DESC, alias DESC
			 LIMIT $3`

	rows, err := c.conn.Query(dctx, stmt, userId, cur.Alias, limit+1)
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}

	defer func() { _ = rows.Close() }()

	data := make([]domain.Analytic, 0, limit+1)
	for rows.Next() {
		var a domain.Analytic
		if err := rows.Scan(&a.Alias, &a.Clicks, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan: %w", err)
		}
		data = append(data, a)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	var nextCursor string

	if len(data) > limit {
		last := data[limit-1]
		cur := Cursor{Alias: last.Alias}
		nextCursor, err = encodeCursor(cur)
		if err != nil {
			return nil, fmt.Errorf("encode cursor: %w", err)
		}
	}

	page := domain.Page[domain.Analytic]{NextCursor: nextCursor}
	if len(data) > 0 {
		page.Data = data[:len(data)-1]
	}
	return &page, nil
}

type Cursor struct {
	Alias string `json:"alias"`
}

func encodeCursor(c Cursor) (string, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("marshal: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func decodeCursor(s string) (Cursor, error) {
	if s == "" {
		return Cursor{}, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		slog.Info("malformed s", "s", s)
		return Cursor{}, fmt.Errorf("base64: %w", err)
	}
	var cur Cursor
	if err := json.Unmarshal(data, &cur); err != nil {
		return Cursor{}, fmt.Errorf("marshal: %w", err)
	}
	return cur, nil
}

func (c *ClickHouse) Put(ctx context.Context, eventId, userId, alias string) error {
	dctx, span := telemetry.NewSpan(ctx, "clickHouse analytics store: put")
	defer span.End()

	stmt := `INSERT INTO analytics.analytics (event_id, user_id, alias) VALUES (?, ?, ?)`
	if err := c.conn.Exec(dctx, stmt, eventId, userId, alias); err != nil {
		span.RecordError(err)
		return err
	}
	return nil
}
