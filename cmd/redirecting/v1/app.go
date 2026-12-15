package v1

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/internal/caches"
	"github.com/AdventurerAmer/shortner/internal/cassandra"
	"github.com/AdventurerAmer/shortner/internal/core/services/redirecting"
	urlmappingdb "github.com/AdventurerAmer/shortner/internal/db/urlmapping"
	"github.com/AdventurerAmer/shortner/internal/redis"
	urlmappingstore "github.com/AdventurerAmer/shortner/internal/stores/urlmapping"
	"github.com/AdventurerAmer/shortner/logging"
)

func Run() int {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		return 1
	}

	logger := cfg.NewLogger().With(slog.String("service", "redirecting"))

	if err := run(cfg, logger); err != nil {
		logger.Error("run failed", "error", err)
		return 1
	}

	return 0
}

func run(cfg *config.Config, logger *logging.Logger) error {
	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	session, err := cassandra.Connect(sigCtx, cfg.Infra.Cassandra.URL)
	if err != nil {
		return fmt.Errorf("cassandra: %w", err)
	}
	defer session.Close()

	if err := cassandra.Migrate(cfg.Infra.Cassandra.URL, urlmappingdb.Migrations); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	
	rdb, err := redis.Connect(sigCtx, cfg.Infra.Redis.URL)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}

	defer func() { _ = rdb.Close() }()

	store := urlmappingstore.NewCassandra(session, "shortner", caches.NewRedis(rdb))

	redirectingCfg := redirecting.Config{Store: store}
	service := redirecting.New(redirectingCfg)

	handlers := newHandlers(service)

	srv := web.New(logger)
	srv.AddCheck("cassandra", func(ctx context.Context) error {
		return cassandra.Ping(ctx, session)
	})

	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))

	srv.Handle("GET /v1/redirect/{alias}", handlers.redirect)

	return srv.Run(sigCtx, ":3035", 10*time.Second)
}
