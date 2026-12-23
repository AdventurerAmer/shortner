package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
)

type handler struct {
	store ports.AnalyticsStore
}

func newHandler(store ports.AnalyticsStore) *handler {
	return &handler{store: store}
}

func (h *handler) onRedirected(ctx context.Context, e domain.Event) error {
	if err := errs.Validate(e); err != nil {
		return err
	}

	var payload domain.RedirectedV1Payload
	if err := json.Unmarshal(e.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal: %w", err)
	}

	if err := errs.Validate(payload); err != nil {
		return err
	}

	if err := h.store.Put(ctx, e.Id.String(), e.AggregateId.String(), payload.Alias); err != nil {
		return fmt.Errorf("put: %w", err)
	}

	return nil
}
