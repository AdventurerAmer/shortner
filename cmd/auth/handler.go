package main

import (
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
)

type handler struct {
	service ports.AuthService
}

func newHandler(service ports.AuthService) *handler {
	return &handler{service: service}
}

func (h *handler) register(w http.ResponseWriter, r *http.Request) error {
	var req ports.RegisterRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.Register(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusCreated, w)
	return nil
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) error {
	var req ports.LoginRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.Login(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) error {
	var req ports.LogoutRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.Logout(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) refresh(w http.ResponseWriter, r *http.Request) error {
	var req ports.RefreshRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.Refresh(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) me(w http.ResponseWriter, r *http.Request) error {
	req := ports.GetUserRequest{Id: web.UserId(r.Context())}
	resp, err := h.service.GetUser(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) sendVerification(w http.ResponseWriter, r *http.Request) error {
	var req ports.SendVerificationRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.SendVerification(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) verify(w http.ResponseWriter, r *http.Request) error {
	token := r.URL.Query().Get("token")
	req := ports.VerifyRequest{Token: token}
	resp, err := h.service.VerifyUser(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) forgotPassword(w http.ResponseWriter, r *http.Request) error {
	var req ports.ForgotPasswordRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.ForgotPassword(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) resetPassword(w http.ResponseWriter, r *http.Request) error {
	var req ports.ResetPasswordRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	resp, err := h.service.ResetPassword(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}
