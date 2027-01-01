package shortening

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

func (h *HTTPHandler) Shorten(w http.ResponseWriter, r *http.Request) error {
	var req ports.ShortenURLRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}
	req.UserId = web.UserId(r.Context())

	resp, err := h.service.Shorten(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusCreated, w)
	return nil
}
