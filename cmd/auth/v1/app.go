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
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/services/auth"
	authdb "github.com/AdventurerAmer/shortner/internal/db/auth"
	"github.com/AdventurerAmer/shortner/internal/platform/nats"
	"github.com/AdventurerAmer/shortner/internal/platform/postgres"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
	authstore "github.com/AdventurerAmer/shortner/internal/stores/auth"
	"github.com/AdventurerAmer/shortner/internal/stores/outbox"
	"github.com/AdventurerAmer/shortner/logging"
)

func Run() int {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		return 1
	}

	logger := cfg.NewLogger().With(slog.String("service", "auth"))
	if err := run(cfg, logger); err != nil {
		logger.Error("failed to run", "error", err)
		return 1
	}

	return 0
}

func run(cfg *config.Config, logger *logging.Logger) error {
	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	pool, err := postgres.Connect(sigCtx, cfg.Infra.Postgres.AuthURL)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()

	if err := postgres.Migrate(cfg.Infra.Postgres.AuthURL, authdb.Migrations); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	bus, err := nats.Connect(cfg.Infra.Nats.URL, "auth", logger)
	if err != nil {
		return err
	}
	defer bus.Close()

	authKey, err := auth.ReadPrivateKey("./secrets/auth/ed25519.pem")
	if err != nil {
		return fmt.Errorf("read auth private key: %w", err)
	}

	pubKey, err := auth.ReadPublicKey("./secrets/auth/ed25519.pub.pem")
	if err != nil {
		return fmt.Errorf("read auth public private key: %w", err)
	}

	store := authstore.NewPostgres(pool)

	authServiceCfg := auth.Config{
		Outbox:     outbox.NewPostgres(pool),
		Store:      store,
		Signer:     auth.NewSigner(authKey, 15*time.Minute),
		RefreshTTL: 30 * 24 * time.Hour,
		Verification: auth.NewTokenManager(
			"the fox jumped over the lazy dog",
			store, domain.TokenKindVerification, 10*time.Minute),
		PasswordReset: auth.NewTokenManager(
			"the fox jumped over the lazy dog",
			store, domain.TokenKindPasswordReset, 10*time.Minute),
	}
	authService := auth.New(authServiceCfg)

	h := newHandler(authService)

	srv := web.New(logger)
	srv.AddCheck("postgres", pool.Ping)

	srv.Go("outbox relay", nats.NewRelay(outbox.NewPostgres(pool), bus, logger).Run)

	srv.Use(web.Observe())
	srv.Use(web.RequestId())
	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))

	authed := web.Authed(auth.NewVerifier(pubKey))

	srv.Handle("POST /v1/auth/register", h.register)
	srv.Handle("POST /v1/auth/login", h.login)
	srv.Handle("POST /v1/auth/logout", h.logout)
	srv.Handle("POST /v1/auth/refresh", h.refresh)

	srv.Handle("GET /v1/auth/me", h.me, authed)

	srv.Handle("POST /v1/auth/verify", h.sendVerification)
	srv.Handle("GET /v1/auth/verify", h.verify)

	srv.Handle("POST /v1/auth/forgot-password", h.forgotPassword)
	srv.Handle("POST /v1/auth/reset-password", h.resetPassword)

	return srv.Run(sigCtx, ":3032", 10*time.Second)
}
