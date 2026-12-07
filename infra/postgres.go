package infra

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/AdventurerAmer/shortner/config"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type postgresConfigWrapper struct {
	config.Postgres
}

func (cfg *postgresConfigWrapper) Connect(ctx context.Context) (Disconnecter, error) {
	connStr := fmt.Sprintf("user=%s password=%s host=%s port=%d dbname=%s sslmode=%s", cfg.Username, cfg.Password, cfg.Host, cfg.Port, cfg.Database, cfg.SSLMode)
	db, err := sql.Open("pgx", connStr)
	if err != nil {
		return nil, fmt.Errorf("'sql.Open' failed: %w", err)
	}

	db.SetMaxOpenConns(cfg.MaxOpenConnections)
	db.SetMaxIdleConns(cfg.MaxIdelConnections)
	db.SetConnMaxIdleTime(cfg.MaxIdelTime)

	if err := db.PingContext(ctx); err != nil {
		return nil, err
	}

	return &Postgres{Database: db}, nil
}

type Postgres struct {
	Database *sql.DB
}

func (p *Postgres) Disconnect(ctx context.Context) error {
	return p.Database.Close()
}

func (p *Postgres) Execute(ctx context.Context, query string) error {
	if _, err := p.Database.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("exec: %w", err)
	}
	return nil
}
