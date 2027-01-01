package redirecting

import (
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
)

type HTTPHandler struct {
	service *Service
}

func NewHTTPHandler(service *Service) *HTTPHandler {
	return &HTTPHandler{service: service}
}

func (h *HTTPHandler) Redirect(w http.ResponseWriter, r *http.Request) error {
	req := ports.RedirectRequest{Alias: r.PathValue("alias")}
	resp, err := h.service.Redirect(r.Context(), req)
	if err != nil {
		return err
	}

	// http.StatusFound represents a temporary (302) redirect, which won't be cached
	// on the client since we need to count clicks
	http.Redirect(w, r, resp.LongURL, http.StatusFound)

	return nil
}
