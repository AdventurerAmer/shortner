package v1

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/health"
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

	serviceCfg := &cfg.Services.Analytics
	logger := cfg.NewLogger().With(slog.String("service", serviceCfg.Name))

	var (
		redisCtx      infra.Redis
		clickHouseCtx infra.ClickHouse
	)

	inf, err := infra.New()
	if err != nil {
		logger.Error("'infra.New()' failed", "error", err)
		return 1
	}
	inf.BindRedis(cfg.Infra.Redis, &redisCtx)
	inf.BindClickHouse(cfg.Infra.ClickHouse, &clickHouseCtx)

	if err := inf.Start(context.Background()); err != nil {
		logger.Error("infrastructure connection failed", "error", err)
		return 1
	}
	defer inf.Shutdown(context.Background())

	redisCache := caches.NewRedis(redisCtx.Client)

	ttl := cfg.Constants.AnalyticClicksCacheTTL
	analyticClicksRepo := analyticsrepo.NewClickHouse(cfg.Infra.ClickHouse.Database, clickHouseCtx.Conn, redisCache, ttl)

	analyticsCfg := analytics.Config{
		AnalyticClicksRepo: analyticClicksRepo,
	}
	service := analytics.New(analyticsCfg)

	readiness := func(ctx context.Context, checks health.Checks) error {
		if err := clickHouseCtx.Conn.Ping(ctx); err != nil {
			checks["clickhouse"] = err.Error()
			return fmt.Errorf("'clickHouseCtx.Conn.Ping' failed: %w", err)
		}
		checks["clickhouse"] = "up"

		if _, err := redisCtx.Client.Ping(ctx).Result(); err != nil {
			checks["redis"] = err.Error()
			return fmt.Errorf("'redisCtx.Client.Ping' failed: %w", err)
		}

		checks["redis"] = "up"

		return nil
	}

	mux := &http.ServeMux{}

	h := newHandlers(service)
	mux.Handle("GET /v1/analytics/{alias}", web.Chain(web.Handler(h.getAnalytic),
		web.Trace(),
		web.Measure(),
		web.Logging(),
		web.Recover(cfg.Env),
		web.Timeout(serviceCfg.DefaultTimeout)))

	app := web.New(serviceCfg, cfg, logger)
	if err := app.Run(mux, readiness); err != nil {
		logger.Error("'app.Run' failed", "error", err)
		return 1
	}

	return 0
}
