package v1

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdventurerAmer/shortner/async/goorch"
	"github.com/AdventurerAmer/shortner/config"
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

	var (
		redisCtx     infra.Redis
		cassandraCtx infra.Cassandra
	)

	inf, err := infra.New()
	if err != nil {
		return err
	}
	inf.BindRedis(cfg.Infra.Redis, &redisCtx)
	inf.BindCassandra(cfg.Infra.Cassandra, &cassandraCtx)

	if err := inf.Start(sigCtx); err != nil {
		return err
	}
	defer inf.Shutdown(context.Background())

	redisCache := caches.NewRedis(redisCtx.Client)

	URLMappingRepo := urlmappingsrepo.NewCassandra(
		cassandraCtx.Session,
		cfg.Infra.Cassandra.Keyspace,
		redisCache)

	redirectingCfg := redirecting.Config{URLMappingRepo: URLMappingRepo}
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
		return err
	}

	handlers := newHandlers(service, eventProducer)

	srv := web.New(logger)
	srv.AddCheck("cassandra", cassandraCtx.Ping)

	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))

	srv.Handle("GET /v1/redirect/{alias}", handlers.redirect)

	return srv.Run(sigCtx, ":3032", 10*time.Second)
}
