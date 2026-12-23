package main

import (
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
)

type handler struct {
	service ports.ShorteningService
}

func newHandler(service ports.ShorteningService) *handler {
	return &handler{service: service}
}

func (h *handler) shorten(w http.ResponseWriter, r *http.Request) error {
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
