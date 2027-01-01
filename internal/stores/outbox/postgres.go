package outbox

import (
	"context"
	"math"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/platform/postgres"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

func (p *Postgres) Add(ctx context.Context, e domain.Event) error {
	const query = `
		INSERT INTO outbox(user_id, type, payload, trace_context)
		VALUES($1, $2, $3, $4)`

	if _, err := postgres.Exec(ctx, p.pool, query, e.AggregateId, e.Type, e.Payload, telemetry.Carry(ctx)); err != nil {
		return err
	}
	notify := `SELECT pg_notify('outbox', '')`
	_, err := postgres.Exec(ctx, p.pool, notify)
	return err
}

func (p *Postgres) WaitForNotification(ctx context.Context, wake chan<- struct{}) error {
	err := p.pool.AcquireFunc(ctx, func(c *pgxpool.Conn) error {
		if _, err := c.Exec(ctx, "LISTEN outbox"); err != nil {
			return err
		}
		for {
			if _, err := c.Conn().WaitForNotification(ctx); err != nil {
				return err
			}
			select {
			case wake <- struct{}{}:
			default:
			}
		}
	})
	return err
}

func (p *Postgres) Claim(ctx context.Context, count int) ([]domain.Event, error) {
	const query = `
		SELECT id, user_id, type, payload, created_at, trace_context FROM outbox
		WHERE published_at IS NULL ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`

	rows, err := postgres.Query(ctx, p.pool, query, count)
	if err != nil {
		return nil, err
	}

	batch, err := pgx.CollectRows(rows,
		func(row pgx.CollectableRow) (e domain.Event, err error) {
			err = row.Scan(&e.Id, &e.AggregateId, &e.Type, &e.Payload, &e.OccurredAt, &e.TraceContent)
			return e, err
		})
	if err != nil {
		return nil, err
	}
	return batch, nil
}

func (p *Postgres) Publish(ctx context.Context, eventIds []uuid.UUID) error {
	const query = `UPDATE outbox SET published_at = now() WHERE id = ANY($1)`
	_, err := postgres.Exec(ctx, p.pool, query, eventIds)
	return err
}

func (p *Postgres) WithTx(
	ctx context.Context,
	do func(context context.Context) error) error {
	return postgres.WithTx(ctx, p.pool, do)
}

func (p *Postgres) RegisterMetrics() {
	query := func(sql string) func() float64 {
		return func() float64 {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			var v float64
			if err := p.pool.QueryRow(ctx, sql).Scan(&v); err != nil {
				return math.NaN() // unknown, which isn't zero
			}
			return v
		}
	}

	promauto.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "outbox_pending_events",
		Help: "Events written to the outbox, and not published yet.",
	}, query(`SELECT count(*) FROM outbox WHERE published_at IS NULL`))

	promauto.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "outbox_lag_seconds",
		Help: "How long the oldest unpublished event has waited.",
	}, query(`SELECT coalesce(extract(epoch FROM now() - min(created_at)), 0)
		FROM outbox WHERE published_at IS NULL`))
}
