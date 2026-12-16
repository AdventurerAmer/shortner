package v1

import (
	"fmt"
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
)

type handler struct {
	service ports.ShorteningService
}

func newHandler(service ports.ShorteningService) *handler {
	return &handler{service: service}
}

func (h *handler) shorten(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: shorten")
	defer span.End()

	var req ports.ShortenURLRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	req.UserId = web.UserId(dctx)

	resp, err := h.service.Shorten(dctx, req)
	if err != nil {
		return fmt.Errorf("shorten: %w", err)
	}

	web.WriteJSON(resp, http.StatusCreated, w)
	return nil
}
