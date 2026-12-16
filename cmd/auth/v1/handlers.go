package v1

import (
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
)

type handler struct {
	service ports.AuthService
}

func newHandler(service ports.AuthService) *handler {
	return &handler{service: service}
}

func (h *handler) register(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: register")
	defer span.End()

	var req ports.RegisterRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.Register(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusCreated, w)
	return nil
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: login")
	defer span.End()

	var req ports.LoginRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.Login(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: logout")
	defer span.End()

	var req ports.LogoutRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.Logout(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) refresh(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: logout")
	defer span.End()

	var req ports.RefreshRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.Refresh(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) me(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: me")
	defer span.End()

	req := ports.GetUserRequest{Id: web.UserId(r.Context())}
	resp, err := h.service.GetUser(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) sendVerification(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: sendVerification")
	defer span.End()

	var req ports.SendVerificationRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.SendVerification(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) verify(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: verify")
	defer span.End()

	token := r.URL.Query().Get("token")
	req := ports.VerifyRequest{Token: token}
	resp, err := h.service.VerifyUser(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) forgotPassword(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: forgotPassword")
	defer span.End()

	var req ports.ForgotPasswordRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.ForgotPassword(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) resetPassword(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: resetPassword")
	defer span.End()

	var req ports.ResetPasswordRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.ResetPassword(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}
