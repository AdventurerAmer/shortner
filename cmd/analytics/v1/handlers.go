package v1

import (
	"fmt"
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/telemetry"
)

type handlers struct {
	service ports.AnalyticsService
}

func newHandlers(service ports.AnalyticsService) *handlers {
	return &handlers{
		service: service,
	}
}

func (h *handlers) getAnalytic(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: get")
	defer span.End()

	req := ports.GetAnalyticRequest{Alias: r.PathValue("alias")}

	resp, err := h.service.Get(dctx, req)
	if err != nil {
		return fmt.Errorf("'service.Get' failed: %w", err)
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}
