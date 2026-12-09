package v1

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/health"
	"github.com/AdventurerAmer/shortner/infra"
	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/services/auth"
	authdb "github.com/AdventurerAmer/shortner/internal/db/auth"
	"github.com/AdventurerAmer/shortner/internal/middlewares"
	"github.com/AdventurerAmer/shortner/internal/postgres"
	"github.com/AdventurerAmer/shortner/internal/repos/authrepo"
	"github.com/AdventurerAmer/shortner/internal/repos/tokensrepo"
	"github.com/AdventurerAmer/shortner/internal/tokens"
	"github.com/AdventurerAmer/shortner/logging"
)

func Run() int {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		return 1
	}

	serviceCfg := &cfg.Services.Auth
	logger := cfg.NewLogger().With(slog.String("service", serviceCfg.Name))
	if err := run(cfg, logger); err != nil {
		logger.Error("failed to run", "error", err)
		return 1
	}

	return 0
}

func run(cfg *config.Config, logger *logging.Logger) error {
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

	if err := inf.Start(context.Background()); err != nil {
		return fmt.Errorf("infra: %w", err)
	}
	defer inf.Shutdown(context.Background())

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
	tokensrepo := tokensrepo.NewPostgres(postgresCtx.Pool)

	authServiceCfg := auth.Config{
		Signer:     auth.NewSigner(authKey, 15*time.Minute),
		RefreshTTL: 30 * 24 * time.Hour,
		Store:      authRepo,
		VerificationTokenManager: tokens.NewManager(
			tokens.NewHMAC(cfg.Tokens.UserVerification.Secret),
			tokensrepo, domain.TokenTypeVerification, cfg.Tokens.UserVerification.ExpiresAfter),
		PasswordResetTokenManager: tokens.NewManager(
			tokens.NewHMAC(cfg.Tokens.UserPasswordReset.Secret),
			tokensrepo, domain.TokenTypePasswordReset, cfg.Tokens.UserPasswordReset.ExpiresAfter),
	}
	authService := auth.New(authServiceCfg)

	readiness := func(ctx context.Context, checks health.Checks) error {
		if err := postgresCtx.Pool.Ping(ctx); err != nil {
			checks["postgres"] = err.Error()
			return fmt.Errorf("'postgresCtx.Database.PingContext' failed: %w", err)
		}

		checks["postgres"] = "up"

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

	handlers := newHandlers(authService)

	mux := http.NewServeMux()

	mux.Handle("POST /v1/auth/register", web.Handler(handlers.register))
	mux.Handle("POST /v1/auth/login", web.Handler(handlers.login))
	mux.Handle("POST /v1/auth/logout", web.Handler(handlers.logout))
	mux.Handle("POST /v1/auth/refresh", web.Handler(handlers.refresh))

	mux.Handle("GET /v1/auth/me", web.Chain(
		web.Handler(handlers.me),
		web.Trace(),
		web.Measure(),
		web.Logging(),
		web.Recover(cfg.Env),
		web.Timeout(cfg.Services.Auth.DefaultTimeout),
		middlewares.Authed(auth.NewVerifier(authPupKey)),
	))

	mux.Handle("POST /v1/auth/verify", web.Handler(handlers.sendVerification))
	mux.Handle("GET /v1/auth/verify", web.Handler(handlers.verify))

	mux.Handle("POST /v1/auth/change-password", web.Chain(
		web.Handler(handlers.changePassword),
		web.Trace(),
		web.Measure(),
		web.Logging(),
		web.Recover(cfg.Env),
		web.Timeout(cfg.Services.Auth.DefaultTimeout),
		middlewares.Authed(auth.NewVerifier(authPupKey)),
	))
	mux.Handle("POST /v1/auth/forgot-password", web.Handler(handlers.forgotPassword))
	mux.Handle("POST /v1/auth/reset-password", web.Handler(handlers.resetPassword))

	app := web.New(&cfg.Services.Auth, cfg, logger)
	if err := app.Run(mux, readiness); err != nil {
		return err
	}

	return nil
}
