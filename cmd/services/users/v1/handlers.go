package v1

import (
	"fmt"
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/middlewares"
	"github.com/AdventurerAmer/shortner/telemetry"
)

type handlers struct {
	service ports.UsersService
}

func newHandlers(service ports.UsersService) *handlers {
	return &handlers{
		service: service,
	}
}

func (h *handlers) get(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: get")
	defer span.End()

	userId := middlewares.UserIdFromContext(dctx)
	resp, err := h.service.Get(dctx, ports.GetUserRequest{Id: userId})
	if err != nil {
		return fmt.Errorf("'service.Get' failed: %w", err)
	}

	return web.WriteJSON(resp, http.StatusOK, w)
}

func (h *handlers) update(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: update")
	defer span.End()

	userId := middlewares.UserIdFromContext(dctx)
	var req ports.UpdateUserRequest
	if err := web.BindJSON(r, &req); err != nil {
		return err
	}

	req.Id = userId
	resp, err := h.service.Update(dctx, req)
	if err != nil {
		return fmt.Errorf("'service.Update' failed: %w", err)
	}

	return web.WriteJSON(resp, http.StatusOK, w)
}
