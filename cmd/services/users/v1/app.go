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
	"github.com/AdventurerAmer/shortner/internal/core/services/auth"
	"github.com/AdventurerAmer/shortner/internal/core/services/users"
	"github.com/AdventurerAmer/shortner/internal/middlewares"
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

	serviceCfg := &cfg.Services.Users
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

	authKey, err := auth.ReadPublicKey("./secrets/auth/ed25519.pub.pem")
	if err != nil {
		logger.Error("read auth public key failed", "error", err)
		return 1
	}

	authRepo := authrepo.NewPostgres(postgresCtx.Pool)

	usersServiceCfg := users.Config{
		UsersRepo: authRepo,
	}

	usersService := users.New(usersServiceCfg)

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

	handlers := newHandlers(usersService)

	mux := http.NewServeMux()

	mux.Handle("GET /api/v1/users/me", web.Chain(
		web.Handler(handlers.get),
		web.Trace(),
		web.Measure(),
		web.Logging(),
		web.Recover(cfg.Env),
		web.Timeout(serviceCfg.DefaultTimeout),
	))

	mux.Handle("PUT /api/v1/users/me", web.Chain(
		web.Handler(handlers.update),
		web.Trace(),
		web.Measure(),
		web.Logging(),
		web.Recover(cfg.Env),
		web.Timeout(serviceCfg.DefaultTimeout),
		middlewares.Authed(auth.NewVerifier(authKey)),
	))

	app := web.New(serviceCfg, cfg, logger)
	if err := app.Run(mux, readiness); err != nil {
		logger.Error("'app.Run' failed", "error", err)
		return 1
	}

	return 0
}
