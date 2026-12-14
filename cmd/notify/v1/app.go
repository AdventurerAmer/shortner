package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/infra"
	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/events"
	"github.com/AdventurerAmer/shortner/logging"
	"github.com/AdventurerAmer/shortner/mailer"
	"github.com/jackc/pgx/v5"
)

func Run(templates *template.Template) int {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		return 1
	}

	serviceCfg := &cfg.Services.Notify
	logger := cfg.NewLogger().With(slog.String("service", serviceCfg.Name))

	if err := run(cfg, logger, templates); err != nil {
		logger.Error("run failed", "error", err)
		return 1
	}

	return 0
}

func run(cfg *config.Config, logger *logging.Logger, templates *template.Template) error {
	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	inf, err := infra.New()
	if err != nil {
		return fmt.Errorf("create infra: %w", err)
	}
	var (
		postgresCtx infra.Postgres
		redisCtx    infra.Redis
	)
	inf.BindPostgres(cfg.Infra.Postgres, &postgresCtx)
	inf.BindRedis(cfg.Infra.Redis, &redisCtx)

	if err := inf.Start(sigCtx); err != nil {
		return fmt.Errorf("connect to infra: %w", err)
	}
	defer inf.Shutdown(context.Background())

	bus, err := events.Connect(cfg.Infra.Nats.URL, "notify", logger)
	if err != nil {
		return err
	}
	defer bus.Close()

	h := &handler{
		cfg:       cfg,
		templates: templates,
		mailer:    mailer.New(&cfg.Mailer),
	}

	srv := web.New(logger)
	srv.AddCheck("postgres", postgresCtx.Pool.Ping)
	srv.AddCheck("nats", bus.Ping)

	srv.Go("user created consumer", events.NewConsumer(
		bus, postgresCtx.Pool, "user created consumer", domain.UserCreatedV1, h.onUserCreated, logger,
	).Run)

	srv.Go("user verification consumer", events.NewConsumer(
		bus, postgresCtx.Pool, "user verification consumer", domain.UserVerifitedV1, h.onUserVerification, logger,
	).Run)

	srv.Go("password reset consumer", events.NewConsumer(
		bus, postgresCtx.Pool, "password reset consumer", domain.PasswordResetV1, h.onPasswordReset, logger,
	).Run)

	return srv.Run(sigCtx, ":3035", 10*time.Second)
}

type handler struct {
	cfg       *config.Config
	store     ports.AuthStore
	templates *template.Template
	mailer    *mailer.Mailer
}

func (h *handler) onUserCreated(ctx context.Context, _ pgx.Tx, e events.Event) error {
	if err := errs.Validate(e); err != nil {
		return err
	}

	var payload domain.UserCreatedV1Payload
	if err := json.Unmarshal(e.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal: %w", err)
	}

	if err := errs.Validate(payload); err != nil {
		return err
	}

	t := payload.VerificationToken
	expiresAt := payload.VerificationTokenExpiresAt
	return h.verifyUser(ctx, e.UserId, t, expiresAt)
}

func (h *handler) onUserVerification(ctx context.Context, _ pgx.Tx, e events.Event) error {
	if err := errs.Validate(e); err != nil {
		return err
	}

	var payload domain.UserVerifiedV1Payload
	if err := json.Unmarshal(e.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal: %w", err)
	}

	if err := errs.Validate(payload); err != nil {
		return err
	}

	return h.verifyUser(ctx, e.UserId, payload.Token, payload.ExpiresAt)
}

func (h *handler) onPasswordReset(ctx context.Context, _ pgx.Tx, e events.Event) error {
	if err := errs.Validate(e); err != nil {
		return err
	}

	var payload domain.PasswordResetV1Payload
	if err := json.Unmarshal(e.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal: %w", err)
	}

	if err := errs.Validate(payload); err != nil {
		return err
	}

	return h.resetPassword(ctx, e.UserId, payload.Token, payload.ExpiresAt)
}

func (h *handler) verifyUser(ctx context.Context, userId uuid.UUID, token string, expiresAt time.Time) error {
	user, err := h.store.GetUser(ctx, userId)
	if err != nil {
		return err
	}

	if user.IsVerified {
		return nil
	}

	now := time.Now().UTC()
	if now.After(expiresAt) {
		return nil
	}

	addr := h.cfg.Services.Auth.Addr()

	data := struct {
		Name      string
		VerifyURL string
		ExpiresIn time.Duration
	}{
		Name: user.Handle,
		// TODO: hardcoding
		VerifyURL: fmt.Sprintf("http://%s/v1/auth/verify?token=%s", addr, token),
		ExpiresIn: expiresAt.Sub(now),
	}

	// TODO: have a buffer bool here...
	var b bytes.Buffer
	if err := h.templates.ExecuteTemplate(&b, "verify.html", data); err != nil {
		return fmt.Errorf("execute template: %w", err)
	}

	message := mailer.Message{
		To:      user.Email,
		Subject: "Verify your account",
		Body:    b.String(),
	}
	if err := h.mailer.Send(message); err != nil {
		return fmt.Errorf("send mail: %w", err)
	}

	return nil
}

func (h *handler) resetPassword(ctx context.Context, userId uuid.UUID, token string, expiresAt time.Time) error {
	user, err := h.store.GetUser(ctx, userId)
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}

	now := time.Now().UTC()
	if now.After(expiresAt) {
		return nil
	}

	addr := h.cfg.Services.Auth.Addr()

	data := struct {
		Name      string
		ResetURL  string
		ExpiresIn time.Duration
	}{
		Name: user.Handle,
		// TODO: hardcoding address
		ResetURL:  fmt.Sprintf("http://%s/v1/auth/reset-password?token=%s", addr, token),
		ExpiresIn: expiresAt.Sub(now),
	}

	// TODO: have a buffer bool here...
	var b bytes.Buffer
	if err := h.templates.ExecuteTemplate(&b, "reset.html", data); err != nil {
		return fmt.Errorf("execute template: %w", err)
	}

	message := mailer.Message{
		To:      user.Email,
		Subject: "Reset your password",
		Body:    b.String(),
	}
	if err := h.mailer.Send(message); err != nil {
		return fmt.Errorf("send mail: %w", err)
	}

	return nil
}
