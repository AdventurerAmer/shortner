package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/internal/core/services/redirecting"
	urlmappingdb "github.com/AdventurerAmer/shortner/internal/db/urlmapping"
	"github.com/AdventurerAmer/shortner/internal/platform/cassandra"
	"github.com/AdventurerAmer/shortner/internal/platform/nats"
	"github.com/AdventurerAmer/shortner/internal/platform/redis"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
	urlmappingstore "github.com/AdventurerAmer/shortner/internal/stores/urlmapping"
	"github.com/AdventurerAmer/shortner/logging"
)

var version = "unknown"

func main() {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := cfg.NewLogger().With(
		slog.String("service", "redirecting"),
		slog.String("version", version),
	)

	if err := run(cfg, logger); err != nil {
		logger.Error("run failed", "error", err)
		os.Exit(1)
	}
}

func run(cfg *config.Config, logger *logging.Logger) error {
	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	session, err := cassandra.Connect(sigCtx, cfg.Infra.Cassandra.URL)
	if err != nil {
		return fmt.Errorf("cassandra: %w", err)
	}
	defer session.Close()

	// TODO: we shouldn't migrate here
	if err := cassandra.Migrate(cfg.Infra.Cassandra.URL, urlmappingdb.Migrations); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	rdb, err := redis.Connect(sigCtx, cfg.Infra.Redis.URL)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}

	defer func() { _ = rdb.Close() }()

	bus, err := nats.Connect(cfg.Infra.Nats.URL, "redirecting", logger)
	if err != nil {
		return fmt.Errorf("nats: %w", err)
	}
	defer bus.Close()

	store := urlmappingstore.NewCassandra(session, redis.NewCache(rdb))
	service, shutdown := redirecting.New(store, bus, 128, 1024)
	defer shutdown()

	srv := web.New(logger)
	srv.AddCheck("cassandra", func(ctx context.Context) error {
		return cassandra.Ping(ctx, session)
	})

	srv.Use(web.Routes())
	srv.Use(web.Observe())
	srv.Use(web.RequestId())
	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))

	srv.Handle("GET /v1/redirect/{alias}", redirecting.NewHTTPHandler(service).Redirect)

	return srv.Run(sigCtx, ":3035", 10*time.Second)
}
