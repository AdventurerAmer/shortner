package v1

import (
	"net/http"
	"strconv"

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
	dctx, span := telemetry.NewSpan(r.Context(), "handler: get analytic")
	defer span.End()

	userId := web.UserId(dctx)

	req := ports.GetAnalyticRequest{
		UserId: userId,
		Alias:  r.PathValue("alias"),
	}

	resp, err := h.service.Get(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *handler) getAnalytics(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: get analytics")
	defer span.End()

	userId := web.UserId(dctx)

	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit > 100 {
		limit = 20
	}

	req := ports.GetAnalyticsRequest{
		UserId: userId,
		Cursor: r.URL.Query().Get("cursor"),
		Limit:  limit,
	}

	resp, err := h.service.GetAll(dctx, req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}
