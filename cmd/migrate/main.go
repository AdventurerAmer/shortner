package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/AdventurerAmer/shortner/config"
	analyticsdb "github.com/AdventurerAmer/shortner/internal/db/analytics"
	authdb "github.com/AdventurerAmer/shortner/internal/db/auth"
	notifydb "github.com/AdventurerAmer/shortner/internal/db/notify"
	urlmappingdb "github.com/AdventurerAmer/shortner/internal/db/urlmapping"
	"github.com/AdventurerAmer/shortner/internal/platform/cassandra"
	"github.com/AdventurerAmer/shortner/internal/platform/clickhouse"

	"github.com/AdventurerAmer/shortner/internal/platform/postgres"
)

var version = "unkown"

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %+v", err)
		os.Exit(1)
	}

	logger := cfg.NewLogger().With(
		slog.String("service", "migrate"),
		slog.String("version", version),
	)
	if err := run(cfg); err != nil {
		logger.Error("run failed", "error", err)
		os.Exit(1)
	}
}

func run(cfg *config.Config) error {
	if err := postgres.Migrate(cfg.Infra.Postgres.AuthURL, authdb.Migrations); err != nil {
		return fmt.Errorf("auth database: %w", err)
	}

	if err := postgres.Migrate(cfg.Infra.Postgres.NotifyURL, notifydb.Migrations); err != nil {
		return fmt.Errorf("notify database: %w", err)
	}

	if err := cassandra.Migrate(cfg.Infra.Cassandra.URL, urlmappingdb.Migrations); err != nil {
		return fmt.Errorf("urlmapping database: %w", err)
	}

	if err := clickhouse.Migrate(cfg.Infra.ClickHouse.URL, analyticsdb.Migrations); err != nil {
		return fmt.Errorf("analytics database: %w", err)
	}

	return nil
}
