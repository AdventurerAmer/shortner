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
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/core/services/auth"
	"github.com/AdventurerAmer/shortner/internal/core/services/shortening"
	urlmappingdb "github.com/AdventurerAmer/shortner/internal/db/urlmapping"
	"github.com/AdventurerAmer/shortner/internal/platform/cassandra"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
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

	logger := cfg.NewLogger().With(slog.String("service", "shortening"))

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

	store := urlmappingstore.NewCassandra(session, ports.NewCacheStub())

	if err := cassandra.Migrate(cfg.Infra.Cassandra.URL, urlmappingdb.Migrations); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	authPupKey, err := auth.ReadPublicKey("./secrets/auth/ed25519.pub.pem")
	if err != nil {
		return fmt.Errorf("read auth public private key: %w", err)
	}

	shorteningCfg := shortening.Config{
		URLPrefix: fmt.Sprintf("%s/v1/redirect", cfg.Services.RedirectingURL),
		Store:     store,
		NodeId:    "s1",
	}
	service := shortening.New(shorteningCfg)
	h := newHandler(service)

	srv := web.New(logger)
	srv.AddCheck("cassandra", func(ctx context.Context) error {
		return cassandra.Ping(ctx, session)
	})

	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))

	authed := web.Authed(auth.NewVerifier(authPupKey))
	srv.Use(authed)

	srv.Handle("POST /v1/shorten", h.shorten)

	return srv.Run(sigCtx, ":3036", 10*time.Second)
}
