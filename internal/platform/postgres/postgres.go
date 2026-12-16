package postgres

import (
	"context"
	"embed"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

const Image = "postgres:18.7-alpine"

// Connect opens a pool of at least conns connections, and checks that the database answers.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MinConns = 4
	cfg.MaxConns = 8
	cfg.MaxConnIdleTime = time.Hour
	cfg.MaxConnLifetimeJitter = 15 * time.Minute
	// Our statements look rows up by a key, so one plan fits every call.
	// Left to itself, Postgres plans some of them again and again.
	cfg.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_generic_plan"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// Migrate applies the migrations that haven't run yet.
func Migrate(url string, fs embed.FS) error {
	src, err := iofs.New(fs, "migrations")
	if err != nil {
		return err
	}
	target := strings.Replace(url, "postgres://", "pgx5://", 1)
	m, err := migrate.NewWithSourceInstance("iofs", src, target)
	if err != nil {
		return err
	}
	defer m.Close()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

func NewTestContainer(t *testing.T, fs embed.FS) *pgxpool.Pool {
	t.Helper()

	ctr, err := postgres.Run(t.Context(), Image)
	if err != nil {
		t.Fatalf("postgres container run: %+v", err)
	}

	testcontainers.CleanupContainer(t, ctr)

	dsn, err := ctr.ConnectionString(t.Context())
	if err != nil {
		t.Fatalf("postgres container dsn: %+v", err)
	}

	pool, err := Connect(t.Context(), dsn)
	if err != nil {
		t.Fatalf("postgres container connect: %+v", err)
	}

	if err := Migrate(dsn, fs); err != nil {
		t.Fatalf("postgres container migrate: %+v", err)
	}

	return pool
}
