package main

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
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
	authstore "github.com/AdventurerAmer/shortner/internal/stores/auth"
	"github.com/AdventurerAmer/shortner/internal/stores/outbox"
	"github.com/AdventurerAmer/shortner/logging"
)

var version = "unkown"

func main() {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := cfg.NewLogger().With(
		slog.String("service", "auth"),
		slog.String("version", version),
	)
	if err := run(cfg, "auth", version, logger); err != nil {
		logger.Error("failed to run", "error", err)
		os.Exit(1)
	}
}

func run(cfg *config.Config, service, version string, logger *logging.Logger) error {
	stopTelemtry, err := telemetry.Setup(context.Background(), telemetry.Options{
		Service: service,
		Version: version,
		Env:     cfg.Env,
	})
	if err != nil {
		return fmt.Errorf("telemetry setup: %w", err)
	}
	defer func() { _ = stopTelemtry(context.Background()) }()

	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	dbURL := cfg.Infra.Postgres.AuthURL

	pool, err := postgres.Connect(sigCtx, dbURL)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()

	postgres.RegisterMetrics("main", pool)

	if err := postgres.Migrate(dbURL, authdb.Migrations); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	bus, err := nats.Connect(cfg.Infra.Nats.URL, service, logger)
	if err != nil {
		return err
	}
	defer bus.Close()

	privateKey, err := auth.ReadPrivateKey("./secrets/auth/ed25519.pem")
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
		Signer:     auth.NewSigner(privateKey, 15*time.Minute),
		RefreshTTL: 30 * 24 * time.Hour,
		Verification: auth.NewTokenManager(
			"the fox jumped over the lazy dog",
			store, domain.TokenKindVerification, 10*time.Minute),
		PasswordReset: auth.NewTokenManager(
			"the fox jumped over the lazy dog",
			store, domain.TokenKindPasswordReset, 10*time.Minute),
	}
	authService := auth.New(authServiceCfg)
	h := auth.NewHTTPHandler(authService)

	srv := web.New(logger)
	srv.AddCheck("postgres", pool.Ping)

	outbox := outbox.NewPostgres(pool)
	outbox.RegisterMetrics()

	srv.Go("outbox relay", nats.NewRelay(outbox, bus, logger).Run)

	srv.Use(web.Routes())
	srv.Use(web.Observe())
	srv.Use(web.RequestId())
	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))

	authed := web.Authed(auth.NewVerifier(pubKey))

	srv.Handle("POST /v1/auth/register", h.Register)
	srv.Handle("POST /v1/auth/login", h.Login)
	srv.Handle("POST /v1/auth/logout", h.Logout)
	srv.Handle("POST /v1/auth/refresh", h.Refresh)

	srv.Handle("GET /v1/auth/me", h.Me, authed)

	srv.Handle("POST /v1/auth/verify", h.SendVerification)
	srv.Handle("GET /v1/auth/verify", h.Verify)

	srv.Handle("POST /v1/auth/forgot-password", h.ForgotPassword)
	srv.Handle("POST /v1/auth/reset-password", h.ResetPassword)

	return srv.Run(sigCtx, ":3032", 10*time.Second)
}
