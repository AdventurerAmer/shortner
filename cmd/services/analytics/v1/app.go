package v1

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/infra"
	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/internal/caches"
	"github.com/AdventurerAmer/shortner/internal/core/services/analytics"
	"github.com/AdventurerAmer/shortner/internal/repos/analyticsrepo"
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

	var (
		clickHouseCtx infra.ClickHouse
		redisCtx      infra.Redis
	)

	inf, err := infra.New()
	if err != nil {
		return err
	}

	inf.BindClickHouse(cfg.Infra.ClickHouse, &clickHouseCtx)
	inf.BindRedis(cfg.Infra.Redis, &redisCtx)

	if err := inf.Start(sigCtx); err != nil {
		return err
	}
	defer inf.Shutdown(context.Background())

	redisCache := caches.NewRedis(redisCtx.Client)

	ttl := cfg.Constants.AnalyticClicksCacheTTL
	analyticClicksRepo := analyticsrepo.NewClickHouse(
		cfg.Infra.ClickHouse.Database, clickHouseCtx.Conn, redisCache, ttl)

	analyticsCfg := analytics.Config{AnalyticClicksRepo: analyticClicksRepo}
	service := analytics.New(analyticsCfg)

	srv := web.New(logger)
	srv.AddCheck("clickhouse", clickHouseCtx.Conn.Ping)

	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))

	h := newHandlers(service)
	srv.Handle("GET /v1/analytics/{alias}", h.getAnalytic)

	return srv.Run(sigCtx, ":3034", 10*time.Second)
}
