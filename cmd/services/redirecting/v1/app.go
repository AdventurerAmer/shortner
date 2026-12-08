package v1

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/AdventurerAmer/shortner/async/goorch"
	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/health"
	"github.com/AdventurerAmer/shortner/infra"
	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/internal/brokers"
	"github.com/AdventurerAmer/shortner/internal/caches"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/core/services/redirecting"
	"github.com/AdventurerAmer/shortner/internal/repos/urlmappingsrepo"
	"github.com/AdventurerAmer/shortner/logging"
)

func Run() int {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		return 1
	}

	serviceCfg := &cfg.Services.Redirecting
	logger := cfg.NewLogger().With(slog.String("service", serviceCfg.Name))

	var (
		redisCtx     infra.Redis
		cassandraCtx infra.Cassandra
	)

	inf, err := infra.New()
	if err != nil {
		logger.Error("'infra.New()' failed", "error", err)
		return 1
	}
	inf.BindRedis(cfg.Infra.Redis, &redisCtx)
	inf.BindCassandra(cfg.Infra.Cassandra, &cassandraCtx)

	if err := inf.Start(context.Background()); err != nil {
		logger.Error("infrastructure connection failed", "error", err)
		return 1
	}
	defer inf.Shutdown(context.Background())

	redisCache := caches.NewRedis(redisCtx.Client)

	URLMappingRepo := urlmappingsrepo.NewCassandra(
		cassandraCtx.Session,
		cfg.Infra.Cassandra.Keyspace,
		redisCache)

	redirectingCfg := redirecting.Config{
		URLMappingRepo: URLMappingRepo,
	}
	service := redirecting.New(redirectingCfg)

	orch := goorch.New(context.Background())
	defer orch.CancelAndWait()

	writer := infra.NewKafkaWriter(cfg.Infra.Kafka, domain.ClicksTopic)
	defer func() {
		err := writer.Close()
		if err != nil {
			logger.Error("failed to close kafka writer", "error", err)
		}
	}()

	producer := brokers.NewKafkaProducer(writer)

	eventProducer, err := ports.NewEventProducer(producer, orch)
	if err != nil {
		logger.Error("create event producer failed", "error", err)
		return 1
	}

	readiness := func(ctx context.Context, checks health.Checks) error {
		if err := cassandraCtx.Ping(ctx); err != nil {
			checks["cassandra"] = err.Error()
			return fmt.Errorf("'cassandraCtx.Ping' failed: %w", err)
		}

		checks["cassandra"] = "up"

		if _, err := redisCtx.Client.Ping(ctx).Result(); err != nil {
			checks["redis"] = err.Error()
			return fmt.Errorf("'redisCtx.Client.Ping' failed: %w", err)
		}

		checks["redis"] = "up"

		if err := infra.PingKafka(ctx, cfg.Infra.Kafka); err != nil {
			checks["kafka"] = err.Error()
			return fmt.Errorf("'infra.PingKafka' failed: %w", err)
		}

		checks["kafka"] = "up"

		return nil
	}

	handlers := newHandlers(service, eventProducer)

	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/redirect/{alias}", web.Chain(
		web.Handler(handlers.redirect),
		web.Trace(),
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
