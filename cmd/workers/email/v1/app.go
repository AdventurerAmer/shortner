package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"time"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/infra"
	"github.com/AdventurerAmer/shortner/internal/apps/worker"
	"github.com/AdventurerAmer/shortner/internal/brokers"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/repos/usersrepo"
	"github.com/AdventurerAmer/shortner/logging"
	"github.com/AdventurerAmer/shortner/mailer"
	"github.com/AdventurerAmer/shortner/telemetry"
	"github.com/AdventurerAmer/shortner/validation"
)

func Run(templates *template.Template) int {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		return 1
	}

	workerCfg := &cfg.Workers.Email
	logger := cfg.NewLogger().With(slog.String("worker", workerCfg.Name))

	inf, err := infra.New()
	if err != nil {
		logger.Error("failed to create to infra", "error", err)
		return 1
	}
	var (
		postgresCtx infra.Postgres
		redisCtx    infra.Redis
	)
	inf.BindPostgres(cfg.Infra.Postgres, &postgresCtx)
	inf.BindRedis(cfg.Infra.Redis, &redisCtx)

	if err := inf.Start(context.Background()); err != nil {
		logger.Error("failed to connect to infra", "error", err)
		return 1
	}
	defer inf.Shutdown(context.Background())

	usersRepo := usersrepo.NewPostgres(postgresCtx.Pool)

	userCreatedReader := infra.NewKafkaReader(cfg.Infra.Kafka, workerCfg.Name, domain.UserCreatedTopic)
	defer func() {
		if err := userCreatedReader.Close(); err != nil {
			logger.Error("'reader.Close' failed", "error", err)
		}
	}()

	userCreatedConsumer := brokers.NewKafkaConsumer(userCreatedReader)

	userVerificationReader := infra.NewKafkaReader(cfg.Infra.Kafka, workerCfg.Name, domain.UserVerificationTopic)
	defer func() {
		if err := userVerificationReader.Close(); err != nil {
			logger.Error("'reader.Close' failed", "error", err)
		}
	}()

	userVerificationConsumer := brokers.NewKafkaConsumer(userVerificationReader)

	userPasswordResetReader := infra.NewKafkaReader(cfg.Infra.Kafka, workerCfg.Name, domain.UserPasswordResetTopic)
	defer func() {
		if err := userVerificationReader.Close(); err != nil {
			logger.Error("'reader.Close' failed", "error", err)
		}
	}()

	userPasswordResetConsumer := brokers.NewKafkaConsumer(userPasswordResetReader)

	app := worker.New(&cfg.Workers.Email, cfg, logger)

	h := &handler{
		cfg:       cfg,
		usersRepo: usersRepo,
		templates: templates,
		mailer:    mailer.New(&cfg.Mailer),
	}

	onUserCreated := func(ctx context.Context, msg ports.ConsumerMessage) error {
		dctx, span := telemetry.NewSpan(ctx, "Email Worker: onUserCreated",
			telemetry.StrAttr("key", msg.Key))
		defer span.End()

		logger := logging.Get(dctx)

		logger.Info("recived event", "status", "started", "key", msg.Key)
		defer logger.Info("recived event", "status", "ended", "key", msg.Key)

		var e domain.UserCreatedEvent
		if err := json.Unmarshal(msg.Data, &e); err != nil {
			return fmt.Errorf("'json.Unmarshal' failed: %w", err)
		}

		if err := h.verifyUser(ctx, e.UserId, e.VerificationToken, e.VerificationTokenExpiresAt); err != nil {
			return fmt.Errorf("'h.verifyUser' failed: %w", err)
		}

		return nil
	}

	onVerificationCreated := func(ctx context.Context, msg ports.ConsumerMessage) error {
		dctx, span := telemetry.NewSpan(ctx, "Email Worker: onVerificationCreated",
			telemetry.StrAttr("key", msg.Key))
		defer span.End()

		logger := logging.Get(dctx)

		logger.Info("recived event", "status", "started", "key", msg.Key)
		defer logger.Info("recived event", "status", "ended", "key", msg.Key)

		var e domain.UserVerificationEvent
		if err := json.Unmarshal(msg.Data, &e); err != nil {
			return fmt.Errorf("'json.Unmarshal' failed: %w", err)
		}

		if err := h.verifyUser(ctx, e.UserId, e.Token, e.ExpiresAt); err != nil {
			return fmt.Errorf("'h.verifyUser' failed: %w", err)
		}

		return nil
	}

	onPasswordReset := func(ctx context.Context, msg ports.ConsumerMessage) error {
		dctx, span := telemetry.NewSpan(ctx, "Email Worker: onPasswordReset",
			telemetry.StrAttr("key", msg.Key))
		defer span.End()

		logger := logging.Get(dctx)

		logger.Info("recived event", "status", "started", "key", msg.Key)
		defer logger.Info("recived event", "status", "ended", "key", msg.Key)

		var e domain.UserPasswordResetEvent
		if err := json.Unmarshal(msg.Data, &e); err != nil {
			return fmt.Errorf("'json.Unmarshal' failed: %w", err)
		}

		if err := h.resetPassword(ctx, e); err != nil {
			return fmt.Errorf("'h.resetPassword' failed: %w", err)
		}

		return nil
	}

	handlers := map[ports.Consumer]ports.ConsumerHandlerFunc{
		userCreatedConsumer:       onUserCreated,
		userVerificationConsumer:  onVerificationCreated,
		userPasswordResetConsumer: onPasswordReset,
	}
	if err := app.Run(handlers); err != nil {
		logger.Error("'app.Run' failed", "error", err)
		return 1
	}

	return 0
}

type handler struct {
	cfg       *config.Config
	usersRepo ports.UsersRepository
	templates *template.Template
	mailer    *mailer.Mailer
}

func (h *handler) verifyUser(ctx context.Context, userId, token string, expiresAt time.Time) error {
	var user *domain.User

	for range 4 {
		var err error
		user, err = h.usersRepo.Get(ctx, userId)
		if err != nil {
			if errors.Is(err, errs.NotFound) {
				// we are sleeping here because we are still waiting on the database to commit the user
				time.Sleep(500 * time.Millisecond)
				continue
			} else {
				return fmt.Errorf("'usersRepo.Get' failed: %w", err)
			}
		} else {
			break
		}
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
		Name:      user.DisplayName,
		VerifyURL: fmt.Sprintf("http://%s/api/v1/auth/verify?token=%s", addr, token),
		ExpiresIn: expiresAt.Sub(now),
	}

	// TODO: have a buffer bool here...
	var b bytes.Buffer
	if err := h.templates.ExecuteTemplate(&b, "verify.html", data); err != nil {
		return fmt.Errorf("'templates.ExecuteTemplate' failed: %w", err)
	}

	message := mailer.Message{
		To:      user.Email,
		Subject: "Verify your account",
		Body:    b.String(),
	}
	if err := h.mailer.Send(message); err != nil {
		return fmt.Errorf("'mailer.Send' failed: %w", err)
	}

	return nil
}

func (h *handler) resetPassword(ctx context.Context, e domain.UserPasswordResetEvent) error {
	if err := validation.Validate(e); err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}

	user, err := h.usersRepo.Get(ctx, e.UserId)
	if err != nil {
		return fmt.Errorf("'usersRepo.Get' failed: %w", err)
	}

	now := time.Now().UTC()
	if now.After(e.ExpiresAt) {
		return nil
	}

	addr := h.cfg.Services.Auth.Addr()

	data := struct {
		Name      string
		ResetURL  string
		ExpiresIn time.Duration
	}{
		Name:      user.DisplayName,
		ResetURL:  fmt.Sprintf("http://%s/api/v1/auth/reset-password?token=%s", addr, e.Token),
		ExpiresIn: e.ExpiresAt.Sub(now),
	}

	// TODO: have a buffer bool here...
	var b bytes.Buffer
	if err := h.templates.ExecuteTemplate(&b, "reset.html", data); err != nil {
		return fmt.Errorf("'templates.ExecuteTemplate' failed: %w", err)
	}

	message := mailer.Message{
		To:      user.Email,
		Subject: "Reset your password",
		Body:    b.String(),
	}
	if err := h.mailer.Send(message); err != nil {
		return fmt.Errorf("'mailer.Send' failed: %w", err)
	}

	return nil
}
