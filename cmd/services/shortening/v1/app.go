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
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/core/services/shortening"
	"github.com/AdventurerAmer/shortner/internal/repos/urlmappingsrepo"
	"github.com/AdventurerAmer/shortner/logging"
	"github.com/AdventurerAmer/shortner/snowflake"
)

func Run() int {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		return 1
	}

	serviceCfg := &cfg.Services.Shortening
	logger := cfg.NewLogger().With(slog.String("service", serviceCfg.Name))

	var cassandraCtx infra.Cassandra

	inf, err := infra.New()
	if err != nil {
		logger.Error("'infra.New()' failed", "error", err)
		return 1
	}
	inf.BindCassandra(cfg.Infra.Cassandra, &cassandraCtx)

	if err := inf.Start(context.Background()); err != nil {
		logger.Error("infrastructure connection failed", "error", err)
		return 1
	}
	defer inf.Shutdown(context.Background())

	urlmappingsRepo := urlmappingsrepo.NewCassandra(cassandraCtx.Session, cfg.Infra.Cassandra.Keyspace, ports.NewCacheStub())

	idGenerator := snowflake.New("sa")
	proto := "https"
	if cfg.Env == config.EnvLocal {
		proto = "http"
	}
	shortURLPrefix := fmt.Sprintf("%s://%s/", proto, cfg.App.Domain)
	shorteningCfg := shortening.Config{
		ShortURLPrefix: shortURLPrefix,
		URLMappingRepo: urlmappingsRepo,
		IdGenerator:    idGenerator,
	}
	service := shortening.New(shorteningCfg)

	readiness := func(ctx context.Context, checks health.Checks) error {
		if err := cassandraCtx.Ping(ctx); err != nil {
			checks["cassandra"] = err.Error()
			return fmt.Errorf("'cassandraCtx.Ping' failed: %w", err)
		}
		checks["cassandra"] = "up"
		return nil
	}

	h := NewHandlers(service)

	mux := http.NewServeMux()

	mux.Handle("POST /v1/shorten", web.Chain(
		web.Handler(h.shorten),
		web.Trace(),
		web.Logging(),
		web.Measure(),
		web.Recover(cfg.Env),
		web.Timeout(serviceCfg.DefaultTimeout)))

	app := web.New(serviceCfg, cfg, logger)
	if err := app.Run(mux, readiness); err != nil {
		logger.Error("'app.Run' failed", "error", err)
		return 1
	}

	return 0
}
