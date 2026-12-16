package v1

import (
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
)

type handler struct {
	service ports.AnalyticsService
}

func newHandlers(service ports.AnalyticsService) *handler {
	return &handler{
		service: service,
	}
}

func (h *handler) getAnalytic(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: get")
	defer span.End()

	req := ports.GetAnalyticRequest{Alias: r.PathValue("alias")}

	resp, err := h.service.Get(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}
