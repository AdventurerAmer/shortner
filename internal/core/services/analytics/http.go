package analytics

import (
	"net/http"
	"strconv"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
)

type httpHandler struct {
	service *Service
}

func NewHTTPHandler(service *Service) *httpHandler {
	return &httpHandler{service: service}
}

func (h *httpHandler) GetAnalytic(w http.ResponseWriter, r *http.Request) error {
	userId := web.UserId(r.Context())

	req := ports.GetAnalyticRequest{
		UserId: userId,
		Alias:  r.PathValue("alias"),
	}

	resp, err := h.service.Get(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}

func (h *httpHandler) GetAnalytics(w http.ResponseWriter, r *http.Request) error {
	userId := web.UserId(r.Context())

	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit > 100 {
		limit = 20
	}

	req := ports.GetAnalyticsRequest{
		UserId: userId,
		Cursor: r.URL.Query().Get("cursor"),
		Limit:  limit,
	}

	resp, err := h.service.GetAll(r.Context(), req)
	if err != nil {
		return err
	}

	web.WriteJSON(resp, http.StatusOK, w)
	return nil
}
