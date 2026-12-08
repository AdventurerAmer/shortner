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
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/services/auth"
	authdb "github.com/AdventurerAmer/shortner/internal/db/auth"
	"github.com/AdventurerAmer/shortner/internal/middlewares"
	"github.com/AdventurerAmer/shortner/internal/postgres"
	"github.com/AdventurerAmer/shortner/internal/repos/tokensrepo"
	"github.com/AdventurerAmer/shortner/internal/repos/usersrepo"
	"github.com/AdventurerAmer/shortner/internal/tokens"
	"github.com/AdventurerAmer/shortner/logging"
	"github.com/AdventurerAmer/shortner/password"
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

	var (
		postgresCtx infra.Postgres
		redisCtx    infra.Redis
	)

	inf, err := infra.New()
	if err != nil {
		logger.Error("'infra.New()' failed", "error", err)
		return 1
	}
	inf.BindRedis(cfg.Infra.Redis, &redisCtx)
	inf.BindPostgres(cfg.Infra.Postgres, &postgresCtx)

	if err := inf.Start(context.Background()); err != nil {
		logger.Error("infrastructure connection failed", "error", err)
		return 1
	}
	defer inf.Shutdown(context.Background())

	if err := postgres.Migrate(cfg.Infra.Postgres.URL, authdb.Migrations); err != nil {
		logger.Error("migrations failed", "error", err)
		return 1
	}

	userCreatedWriter := infra.NewKafkaWriter(cfg.Infra.Kafka, domain.UserCreatedTopic)
	defer func() {
		err := userCreatedWriter.Close()
		if err != nil {
			logger.Error("failed to close kafka writer", "error", err)
		}
	}()

	userVerificationWriter := infra.NewKafkaWriter(cfg.Infra.Kafka, domain.UserVerificationTopic)
	defer func() {
		err := userVerificationWriter.Close()
		if err != nil {
			logger.Error("failed to close kafka writer", "error", err)
		}
	}()

	userPasswordResetWriter := infra.NewKafkaWriter(cfg.Infra.Kafka, domain.UserVerificationTopic)
	defer func() {
		err := userPasswordResetWriter.Close()
		if err != nil {
			logger.Error("failed to close kafka writer", "error", err)
		}
	}()

	userCreatedProducer := brokers.NewKafkaProducer(userCreatedWriter)
	userVerificationProducer := brokers.NewKafkaProducer(userVerificationWriter)
	userPasswordResetProducer := brokers.NewKafkaProducer(userPasswordResetWriter)

	// redisCache := caches.NewRedis(redisCtx.Client)
	usersRepo := usersrepo.NewPostgres(postgresCtx.Pool)
	tokensrepo := tokensrepo.NewPostgres(postgresCtx.Pool)

	authServiceCfg := auth.Config{
		Transactor:                postgres.NewTransactor(postgresCtx.Pool),
		UsersRepo:                 usersRepo,
		PasswordManager:           password.NewArgon2(),
		UserCreatedProducer:       userCreatedProducer,
		UserVerficiationProducer:  userVerificationProducer,
		UserPasswordResetProducer: userPasswordResetProducer,
		VerificationTokenManager: tokens.NewManager(
			tokens.NewHMAC(cfg.Tokens.UserVerification.Secret),
			tokensrepo, domain.TokenTypeVerification, cfg.Tokens.UserVerification.ExpiresAfter),
		PasswordResetTokenManager: tokens.NewManager(
			tokens.NewHMAC(cfg.Tokens.UserPasswordReset.Secret),
			tokensrepo, domain.TokenTypePasswordReset, cfg.Tokens.UserPasswordReset.ExpiresAfter),
		JWTSecret:            cfg.Auth.Secret,
		JWTIssuer:            cfg.App.Name,
		JWTTokenExpiresAfter: cfg.Auth.TokenExpiresAfter,
	}
	authService := auth.New(authServiceCfg)

	orch := goorch.New(context.Background())
	defer orch.CancelAndWait()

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

	mux.Handle("POST /api/v1/auth/register", web.Handler(handlers.register))
	mux.Handle("POST /api/v1/auth/login", web.Handler(handlers.login))

	mux.Handle("POST /api/v1/auth/verify", web.Handler(handlers.sendVerification))
	mux.Handle("GET /api/v1/auth/verify", web.Handler(handlers.verify))

	mux.Handle("POST /api/v1/auth/change-password", web.Chain(
		web.Handler(handlers.changePassword),
		web.Trace(),
		web.Measure(),
		web.Logging(),
		web.Recover(cfg.Env),
		web.Timeout(serviceCfg.DefaultTimeout),
		middlewares.NewAuth(authService),
	))
	mux.Handle("POST /api/v1/auth/forgot-password", web.Handler(handlers.forgotPassword))
	mux.Handle("POST /api/v1/auth/reset-password", web.Handler(handlers.resetPassword))

	app := web.New(serviceCfg, cfg, logger)
	if err := app.Run(mux, readiness); err != nil {
		logger.Error("'app.Run' failed", "error", err)
		return 1
	}

	return 0
}
