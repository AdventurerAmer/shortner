package auth

import (
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
)

type HTTPHandler struct {
	service *Service
}

func NewHTTPHandler(service *Service) *HTTPHandler {
	return &HTTPHandler{service: service}
}

func (h *HTTPHandler) Register(w http.ResponseWriter, r *http.Request) error {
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

func (h *HTTPHandler) Login(w http.ResponseWriter, r *http.Request) error {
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

func (h *HTTPHandler) Logout(w http.ResponseWriter, r *http.Request) error {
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

func (h *HTTPHandler) Refresh(w http.ResponseWriter, r *http.Request) error {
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

func (h *HTTPHandler) Me(w http.ResponseWriter, r *http.Request) error {
	req := ports.GetUserRequest{Id: web.UserId(r.Context())}
	resp, err := h.service.GetUser(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *HTTPHandler) SendVerification(w http.ResponseWriter, r *http.Request) error {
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

func (h *HTTPHandler) Verify(w http.ResponseWriter, r *http.Request) error {
	token := r.URL.Query().Get("token")
	req := ports.VerifyRequest{Token: token}
	resp, err := h.service.VerifyUser(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *HTTPHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) error {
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

func (h *HTTPHandler) ResetPassword(w http.ResponseWriter, r *http.Request) error {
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
