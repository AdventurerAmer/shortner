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
