package v1

import (
	"fmt"
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
)

type handler struct {
	service ports.RedirectingService
}

func newHandler(service ports.RedirectingService) *handler {
	return &handler{service: service}
}

func (h *handler) redirect(w http.ResponseWriter, r *http.Request) error {
	dctx, span := telemetry.NewSpan(r.Context(), "handler: redirect")
	defer span.End()

	req := ports.RedirectRequest{Alias: r.PathValue("alias")}
	resp, err := h.service.Redirect(dctx, req)
	if err != nil {
		return fmt.Errorf("redirect: %w", err)
	}

	// TODO: do analyics here

	// http.StatusFound represents a temporary (302) redirect
	http.Redirect(w, r, resp.LongURL, http.StatusFound)

	return nil
}
