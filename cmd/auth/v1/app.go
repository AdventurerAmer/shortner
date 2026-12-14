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
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/services/auth"
	authdb "github.com/AdventurerAmer/shortner/internal/db/auth"
	"github.com/AdventurerAmer/shortner/internal/events"
	"github.com/AdventurerAmer/shortner/internal/postgres"
	"github.com/AdventurerAmer/shortner/internal/repos/authrepo"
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

	var (
		postgresCtx infra.Postgres
		redisCtx    infra.Redis
	)

	inf, err := infra.New()
	if err != nil {
		return fmt.Errorf("infra: %w", err)
	}
	inf.BindRedis(cfg.Infra.Redis, &redisCtx)
	inf.BindPostgres(cfg.Infra.Postgres, &postgresCtx)

	if err := inf.Start(sigCtx); err != nil {
		return fmt.Errorf("infra: %w", err)
	}
	defer inf.Shutdown(context.Background())

	bus, err := events.Connect(cfg.Infra.Nats.URL, "auth", logger)
	if err != nil {
		return err
	}
	defer bus.Close()

	if err := postgres.Migrate(cfg.Infra.Postgres.URL, authdb.Migrations); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	authKey, err := auth.ReadPrivateKey("./secrets/auth/ed25519.pem")
	if err != nil {
		return fmt.Errorf("read auth private key: %w", err)
	}

	authPupKey, err := auth.ReadPublicKey("./secrets/auth/ed25519.pub.pem")
	if err != nil {
		return fmt.Errorf("read auth public private key: %w", err)
	}

	authRepo := authrepo.NewPostgres(postgresCtx.Pool)

	authServiceCfg := auth.Config{
		Signer:     auth.NewSigner(authKey, 15*time.Minute),
		RefreshTTL: 30 * 24 * time.Hour,
		Store:      authRepo,
		Verification: auth.NewTokenManager(
			cfg.Tokens.UserVerification.Secret,
			authRepo, domain.TokenKindVerification, cfg.Tokens.UserVerification.ExpiresAfter),
		PasswordReset: auth.NewTokenManager(
			cfg.Tokens.UserPasswordReset.Secret,
			authRepo, domain.TokenKindPasswordReset, cfg.Tokens.UserPasswordReset.ExpiresAfter),
	}
	authService := auth.New(authServiceCfg)

	h := newHandlers(authService)

	srv := web.New(logger)
	srv.AddCheck("postgres", postgresCtx.Pool.Ping)

	srv.Go("outbox relay", events.NewRelay(postgresCtx.Pool, bus, logger).Run)

	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))

	authed := web.Authed(auth.NewVerifier(authPupKey))

	srv.Handle("POST /v1/auth/register", h.register)
	srv.Handle("POST /v1/auth/login", h.login)
	srv.Handle("POST /v1/auth/logout", h.logout)
	srv.Handle("POST /v1/auth/refresh", h.refresh)

	srv.Handle("GET /v1/auth/me", h.me, authed)

	srv.Handle("POST /v1/auth/verify", h.sendVerification)
	srv.Handle("GET /v1/auth/verify", h.verify)

	srv.Handle("POST /v1/auth/forgot-password", h.forgotPassword)
	srv.Handle("POST /v1/auth/reset-password", h.resetPassword)

	return srv.Run(sigCtx, ":3031", 10*time.Second)
}
