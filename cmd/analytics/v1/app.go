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
	"github.com/AdventurerAmer/shortner/internal/clickhouse"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/core/services/analytics"
	analyticsstore "github.com/AdventurerAmer/shortner/internal/stores/analytics"
	"github.com/AdventurerAmer/shortner/logging"
)

func Run() int {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		return 1
	}

	logger := cfg.NewLogger().With(slog.String("service", "analytics"))

	if err := run(cfg, logger); err != nil {
		logger.Error("run failed", "error", err)
		return 1
	}
	return 0
}

func run(cfg *config.Config, logger *logging.Logger) error {
	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	conn, err := clickhouse.Connect(sigCtx, cfg.Infra.ClickHouse.URL)
	if err != nil {
		return fmt.Errorf("click house: %w", err)
	}
	defer func() { _ = conn.Close() }()

	store := analyticsstore.NewClickHouse(conn, ports.NewCacheStub(), 5*time.Minute)

	analyticsCfg := analytics.Config{Store: store}
	service := analytics.New(analyticsCfg)

	srv := web.New(logger)
	srv.AddCheck("clickhouse", conn.Ping)

	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))

	h := newHandlers(service)
	srv.Handle("GET /v1/analytics/{alias}", h.getAnalytic)

	return srv.Run(sigCtx, ":3031", 10*time.Second)
}
