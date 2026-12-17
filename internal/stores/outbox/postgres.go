package outbox

import (
	"context"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/platform/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

func (p *Postgres) Add(ctx context.Context, e domain.Event) error {
	const query = `
		INSERT INTO outbox(user_id, type, payload)
		VALUES($1, $2, $3)`

	if _, err := postgres.Exec(ctx, p.pool, query, e.UserId, e.Type, e.Payload); err != nil {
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
		SELECT id, user_id, type, payload, created_at FROM outbox
		WHERE published_at IS NULL ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`

	rows, err := postgres.Query(ctx, p.pool, query, count)
	if err != nil {
		return nil, err
	}

	batch, err := pgx.CollectRows(rows,
		func(row pgx.CollectableRow) (e domain.Event, err error) {
			err = row.Scan(&e.Id, &e.UserId, &e.Type, &e.Payload, &e.CreatedAt)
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
