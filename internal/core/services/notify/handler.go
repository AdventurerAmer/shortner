package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/mailer"
)

type Handler struct {
	authURL   string
	templates *template.Template
	mailer    *mailer.Mailer
}

func NewHandler(authURL string, templates *template.Template, mailer *mailer.Mailer) *Handler {
	return &Handler{
		authURL:   authURL,
		templates: templates,
		mailer:    mailer,
	}
}

func (h *Handler) OnUserCreated(ctx context.Context, e domain.Event) error {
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
	return h.verifyUser(ctx, payload.Handle, payload.Email, t, expiresAt)
}

func (h *Handler) OnUserVerification(ctx context.Context, e domain.Event) error {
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

	return h.verifyUser(ctx, payload.Handle, payload.Email, payload.Token, payload.ExpiresAt)
}

func (h *Handler) OnPasswordReset(ctx context.Context, e domain.Event) error {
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

	return h.resetPassword(ctx, payload.Handle, payload.Email, payload.Token, payload.ExpiresAt)
}

func (h *Handler) verifyUser(ctx context.Context, handle, email string, token string, expiresAt time.Time) error {
	now := time.Now().UTC()
	if now.After(expiresAt) {
		return nil
	}

	data := struct {
		Name      string
		VerifyURL string
		ExpiresIn time.Duration
	}{
		Name: handle,
		// TODO: hardcoding
		VerifyURL: fmt.Sprintf("%s/v1/auth/verify?token=%s", h.authURL, token),
		ExpiresIn: expiresAt.Sub(now),
	}

	// TODO: have a buffer bool here...
	var b bytes.Buffer
	if err := h.templates.ExecuteTemplate(&b, "verify.html", data); err != nil {
		return fmt.Errorf("execute template: %w", err)
	}

	message := mailer.Message{
		To:      email,
		Subject: "Verify your account",
		Body:    b.String(),
	}
	if err := h.mailer.Send(ctx, message); err != nil {
		return fmt.Errorf("send mail: %w", err)
	}

	return nil
}

func (h *Handler) resetPassword(ctx context.Context, handle, email string, token string, expiresAt time.Time) error {
	now := time.Now().UTC()
	if now.After(expiresAt) {
		return nil
	}

	data := struct {
		Name      string
		ResetURL  string
		ExpiresIn time.Duration
	}{
		Name: handle,
		// TODO: hardcoding address
		ResetURL:  fmt.Sprintf("%s/v1/auth/reset-password?token=%s", h.authURL, token),
		ExpiresIn: expiresAt.Sub(now),
	}

	// TODO: have a buffer bool here...
	var b bytes.Buffer
	if err := h.templates.ExecuteTemplate(&b, "reset.html", data); err != nil {
		return fmt.Errorf("execute template: %w", err)
	}

	message := mailer.Message{
		To:      email,
		Subject: "Reset your password",
		Body:    b.String(),
	}
	if err := h.mailer.Send(ctx, message); err != nil {
		return fmt.Errorf("send mail: %w", err)
	}

	return nil
}
