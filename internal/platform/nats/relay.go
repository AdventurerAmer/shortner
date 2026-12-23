package nats

import (
	"context"
	"fmt"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
	"github.com/AdventurerAmer/shortner/logging"
	"github.com/google/uuid"
)

const (
	relayBatch = 100
	relayEvery = 5 * time.Second
)

type Relay struct {
	store  ports.OutboxStore
	bus    *Bus
	logger *logging.Logger
}

func NewRelay(store ports.OutboxStore, bus *Bus, logger *logging.Logger) *Relay {
	return &Relay{store: store, bus: bus, logger: logger}
}

func (r *Relay) Run(ctx context.Context) error {
	wake := make(chan struct{}, 1)
	go r.listen(ctx, wake)
	for {
		n, err := r.drain(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			r.logger.WarnContext(ctx, "outbox: not published yet", "error", err)
		}
		if n == relayBatch {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-wake:
		case <-time.After(relayEvery):
		}
	}
}

func (r *Relay) listen(ctx context.Context, wake chan<- struct{}) {
	for {
		err := r.store.WaitForNotification(ctx, wake)
		if ctx.Err() != nil {
			return
		}

		r.logger.WarnContext(ctx, "outbox: not listening, waiting for a few seconds instead", "err", err)

		select {
		case <-ctx.Done():
		case <-time.After(relayEvery):
		}
	}
}

func (r *Relay) drain(ctx context.Context) (int, error) {
	var sent []uuid.UUID
	var failed error
	err := r.store.WithTx(ctx, func(tctx context.Context) error {
		batch, err := r.store.Claim(tctx, relayBatch)
		if err != nil {
			return fmt.Errorf("claim: %w", err)
		}

		for _, e := range batch {
			if failed = r.bus.Publish(telemetry.Extract(tctx, e.TraceContent), e); failed != nil {
				break
			}
			sent = append(sent, e.Id)
		}

		if err := r.store.Publish(tctx, sent); err != nil {
			return fmt.Errorf("publish: %w", err)
		}

		return nil
	})
	if err != nil {
		return 0, err
	}
	if len(sent) > 0 {
		r.logger.InfoContext(ctx, "outbox: published", "events", len(sent))
	}
	return len(sent), failed
}
