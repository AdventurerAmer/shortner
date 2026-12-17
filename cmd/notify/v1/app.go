package v1

import (
	"context"
	"fmt"
	"html/template"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	notifydb "github.com/AdventurerAmer/shortner/internal/db/notify"
	"github.com/AdventurerAmer/shortner/internal/mailer"
	"github.com/AdventurerAmer/shortner/internal/platform/nats"
	"github.com/AdventurerAmer/shortner/internal/platform/postgres"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
	"github.com/AdventurerAmer/shortner/internal/stores/processedevents"
	"github.com/AdventurerAmer/shortner/logging"
)

func Run(templates *template.Template) int {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		return 1
	}

	logger := cfg.NewLogger().With(slog.String("service", "notify"))

	if err := run(cfg, logger, templates); err != nil {
		logger.Error("run failed", "error", err)
		return 1
	}

	return 0
}

func run(cfg *config.Config, logger *logging.Logger, templates *template.Template) error {
	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	dbURL := cfg.Infra.Postgres.NotifyURL
	pool, err := postgres.Connect(sigCtx, dbURL)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()

	if err := postgres.Migrate(dbURL, notifydb.Migrations); err != nil {
		return fmt.Errorf("migrations failed: %w", err)
	}

	store := processedevents.NewPostgres(pool)

	bus, err := nats.Connect(cfg.Infra.Nats.URL, "notify", logger)
	if err != nil {
		return err
	}
	defer bus.Close()

	h := &handler{
		authURL:   cfg.Services.AuthURL,
		templates: templates,
		mailer:    mailer.New(&cfg.Mailer),
	}

	srv := web.New(logger)
	srv.AddCheck("postgres", pool.Ping)
	srv.AddCheck("nats", bus.Ping)

	srv.Go("user created consumer", nats.NewConsumer(
		bus, store, "user-created", domain.UserCreatedV1, h.onUserCreated, logger,
	).Run)

	srv.Go("user verification consumer", nats.NewConsumer(
		bus, store, "user-verification", domain.UserVerifitedV1, h.onUserVerification, logger,
	).Run)

	srv.Go("password reset consumer", nats.NewConsumer(
		bus, store, "password-reset", domain.PasswordResetV1, h.onPasswordReset, logger,
	).Run)

	return srv.Run(sigCtx, ":3034", 10*time.Second)
}
