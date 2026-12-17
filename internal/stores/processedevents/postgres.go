package processedevents

import (
	"context"

	"github.com/AdventurerAmer/shortner/internal/platform/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

func (p *Postgres) Process(ctx context.Context, consumer string, eventId uuid.UUID) (bool, error) {
	const query = `
		INSERT INTO processed_events(consumer, event_id)
		VALUES ($1, $2) ON CONFLICT DO NOTHING`

	tag, err := postgres.Exec(ctx, p.pool, query, consumer, eventId)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (p *Postgres) WithTx(
	ctx context.Context,
	do func(context context.Context) error) error {
	return postgres.WithTx(ctx, p.pool, do)
}
