package infra

import (
	"context"
	"fmt"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/internal/postgres"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type postgresConfigWrapper struct {
	config.Postgres
}

func (cfg *postgresConfigWrapper) Connect(ctx context.Context) (Disconnecter, error) {
	pool, err := postgres.Connect(ctx, cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("postgres connect: %w", err)
	}
	return &Postgres{Pool: pool}, nil
}

type Postgres struct {
	Pool *pgxpool.Pool
}

func (p *Postgres) Disconnect(ctx context.Context) error {
	p.Pool.Close()
	return nil
}
