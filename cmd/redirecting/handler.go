package main

import (
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
)

type handler struct {
	service ports.RedirectingService
}

func newHandler(service ports.RedirectingService) *handler {
	return &handler{service: service}
}

func (h *handler) redirect(w http.ResponseWriter, r *http.Request) error {
	req := ports.RedirectRequest{Alias: r.PathValue("alias")}
	resp, err := h.service.Redirect(r.Context(), req)
	if err != nil {
		return err
	}

	// http.StatusFound represents a temporary (302) redirect
	http.Redirect(w, r, resp.LongURL, http.StatusFound)

	return nil
}
