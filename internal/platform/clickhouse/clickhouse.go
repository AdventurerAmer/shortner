package clickhouse

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"testing"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/clickhouse"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/testcontainers/testcontainers-go"
	testclickhouse "github.com/testcontainers/testcontainers-go/modules/clickhouse"
)

const Image = "clickhouse/clickhouse-server:26.8-alpine"

func Connect(ctx context.Context, dsn string) (clickhouse.Conn, error) {
	opts, err := clickhouse.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}

	conn, err := clickhouse.Open(opts)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}

	if err := conn.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping: %w", err)
	}

	return conn, nil
}

// Migrate applies the migrations that haven't run yet.
func Migrate(url string, fs embed.FS) error {
	src, err := iofs.New(fs, "migrations")
	if err != nil {
		return err
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, url)
	if err != nil {
		return err
	}
	defer m.Close()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

func NewTestContainer(t *testing.T, fs embed.FS) clickhouse.Conn {
	t.Helper()

	user, password, dbname := "shortner", "shortner", "analytics"
	ctr, err := testclickhouse.Run(t.Context(), Image,
		testclickhouse.WithUsername(user),
		testclickhouse.WithPassword(password),
		testclickhouse.WithDatabase(dbname),
	)
	if err != nil {
		t.Fatalf("clickhouse container run: %+v", err)
	}
	testcontainers.CleanupContainer(t, ctr)

	dsn, err := ctr.ConnectionString(t.Context())
	if err != nil {
		t.Fatalf("clickhouse container conn str: %+v", err)
	}

	conn, err := Connect(t.Context(), dsn)
	if err != nil {
		t.Fatalf("clickhouse container connect: %+v", err)
	}

	if err := Migrate(dsn, fs); err != nil {
		t.Fatalf("clickhouse container migrate: %+v", err)
	}

	return conn
}
