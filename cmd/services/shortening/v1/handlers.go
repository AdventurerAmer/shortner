package v1

import (
	"fmt"
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/telemetry"
	"github.com/google/uuid"
)

type handlers struct {
	service ports.ShorteningService
}

func NewHandlers(service ports.ShorteningService) *handlers {
	return &handlers{
		service: service,
	}
}

func (h *handlers) shorten(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: shorten")
	defer span.End()

	var req ports.ShortenURLRequest
	if err := web.ReadJSON(r, &req); err != nil {
		return err
	}

	userId := uuid.NewString() // @Temprary: using uuid for now...
	resp, err := h.service.Shorten(dctx, userId, req)
	if err != nil {
		return fmt.Errorf("shorten: %w", err)
	}

	web.WriteJSON(resp, http.StatusCreated, w)
	return nil
}
