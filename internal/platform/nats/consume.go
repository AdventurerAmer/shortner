package nats

import (
	"context"
	"fmt"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/logging"
	"github.com/nats-io/nats.go/jetstream"
)

const (
	ackWait       = 30 * time.Second
	handleTimeout = 10 * time.Second
	maxDeliver    = 5
)

var retryAfter = []time.Duration{
	time.Second,
	2 * time.Second,
	5 * time.Second,
	15 * time.Second,
}

type Handler func(ctx context.Context, e domain.Event) error

type Consumer struct {
	bus     *Bus
	store   ports.ProcessedEventsStore
	name    string
	subject string
	handle  Handler
	logger  *logging.Logger
}

func NewConsumer(
	bus *Bus,
	store ports.ProcessedEventsStore,
	name string,
	subject string,
	handle Handler,
	logger *logging.Logger,
) *Consumer {
	return &Consumer{
		bus:     bus,
		store:   store,
		name:    name,
		subject: subject,
		handle:  handle,
		logger:  logger,
	}
}

func (c *Consumer) Run(ctx context.Context) error {
	for {
		err := c.consume(ctx)
		if ctx.Err() != nil {
			return nil
		}
		c.logger.WarnContext(ctx, "events: consumer stopped, starting again", "error", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
	}
}

func (c *Consumer) Handle(ctx context.Context, e domain.Event) (fresh bool, err error) {
	err = c.store.WithTx(ctx, func(tctx context.Context) error {
		fresh, err = c.store.Process(tctx, c.name, e.Id)
		if err != nil {
			return fmt.Errorf("process: %w", err)
		}
		if !fresh {
			c.logger.Info("processed before")
			return nil
		}
		return c.handle(tctx, e)
	})
	return fresh && err == nil, err
}

func (c *Consumer) consume(ctx context.Context) error {
	if err := c.bus.stream(ctx); err != nil {
		return err
	}
	cons, err := c.bus.js.CreateOrUpdateConsumer(ctx, streamName, jetstream.ConsumerConfig{
		Durable:       c.name,
		FilterSubject: c.subject,
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       ackWait,
		MaxDeliver:    maxDeliver,
	})
	if err != nil {
		return err
	}
	msgs, err := cons.Messages(jetstream.PullMaxMessages(1))
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, msgs.Stop)()
	defer msgs.Stop()
	for {
		msg, err := msgs.Next()
		if err != nil {
			return err
		}
		c.deliver(ctx, msg)
	}
}

func (c *Consumer) deliver(ctx context.Context, msg jetstream.Msg) {
	meta, err := msg.Metadata()
	if err != nil {
		return
	}

	logger := c.logger.With("seq", meta.Sequence.Stream, "delivery", meta.NumDelivered)
	e, err := domain.DecodeEvent(msg.Data())
	if err != nil {
		// Nobody will ever be able to read this one. Trying again can't help.
		logger.ErrorContext(ctx, "events: parked, can't be read", "error", err)
		_ = msg.TermWithReason("can't be read")
	}
	logger = logger.With("event", e.Id, "type", e.Type, "userId", e.AggregateId)
	hctx, cancel := context.WithTimeout(ctx, handleTimeout)
	defer cancel()

	switch fresh, err := c.Handle(hctx, e); {
	case err == nil && !fresh:
		logger.InfoContext(ctx, "events: seen before, skipped")
		_ = msg.Ack()
	case err == nil:
		logger.InfoContext(ctx, "events: handled")
		_ = msg.Ack()
	case meta.NumDelivered >= maxDeliver:
		logger.ErrorContext(ctx, "events: parked, out of tries", "err", err)
		_ = msg.TermWithReason("out of tries")
	default:
		wait := retryAfter[min(int(meta.NumDelivered), len(retryAfter))-1]
		logger.WarnContext(ctx, "events: failed, will try again", "in", wait.String(), "err", err)
		_ = msg.NakWithDelay(wait)
	}
}
