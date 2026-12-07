package v1

import (
	"fmt"
	"net/http"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/telemetry"
	"github.com/google/uuid"
)

type handlers struct {
	service       ports.RedirectingService
	eventProducer *ports.EventProducer
}

func newHandlers(service ports.RedirectingService, eventProducer *ports.EventProducer) *handlers {
	return &handlers{
		service:       service,
		eventProducer: eventProducer,
	}
}

func (h *handlers) redirect(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: redirect")
	defer span.End()

	req := ports.RedirectRequest{
		Alias: r.PathValue("alias"),
	}

	resp, err := h.service.Redirect(dctx, req)
	if err != nil {
		return fmt.Errorf("'service.Redirect' failed: %w", err)
	}

	event := domain.ClickEvent{
		Id:        uuid.NewString(),
		Alias:     req.Alias,
		Timestamp: time.Now().UTC(),
	}
	h.eventProducer.Fire(dctx, event)

	// http.StatusFound represents a temporary (302) redirect
	http.Redirect(w, r, resp.LongURL, http.StatusFound)
	return nil
}
