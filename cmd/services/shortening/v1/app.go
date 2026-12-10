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

	if err := run(cfg, logger); err != nil {
		logger.Error("run failed", "error", err)
		return 1
	}

	return 0
}

func run(cfg *config.Config, logger *logging.Logger) error {
	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var cassandraCtx infra.Cassandra

	inf, err := infra.New()
	if err != nil {
		return err
	}
	inf.BindCassandra(cfg.Infra.Cassandra, &cassandraCtx)

	if err := inf.Start(sigCtx); err != nil {
		return err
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

	h := NewHandlers(service)

	srv := web.New(logger)
	srv.AddCheck("cassandra", cassandraCtx.Ping)

	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))

	srv.Handle("POST /v1/shorten", h.shorten)

	return srv.Run(sigCtx, ":3033", 10*time.Second)
}
