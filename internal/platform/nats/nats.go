package nats

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const (
	streamName     = "SHORTNER"
	streamSubjects = "shortner.>"
)

type Bus struct {
	nc       *nats.Conn
	js       jetstream.JetStream
	streamed atomic.Bool
}

func Connect(url, name string, logger *slog.Logger) (*Bus, error) {
	nc, err := nats.Connect(url,
		nats.Name(name),
		nats.Timeout(2*time.Second),
		nats.ReconnectWait(time.Second),
		nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(-1),
		nats.ReconnectBufSize(-1),
		nats.ReconnectHandler(func(c *nats.Conn) { logger.Info("nats: reconnected") }),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if err != nil {
				logger.Warn("nats: disconnected", "error", err)
			}
		}),
		nats.ErrorHandler(func(_ *nats.Conn, sub *nats.Subscription, err error) {
			if sub != nil {
				logger.Error("nats error", "subject", sub.Subject, "err", err)
				return
			}
			logger.Error("nats error", "err", err)
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("nats: %w", err)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("nats: %w", err)
	}
	return &Bus{nc: nc, js: js}, nil
}

func (b *Bus) Close() {
	_ = b.nc.Drain()
}

func (b *Bus) Ping(ctx context.Context) error {
	return b.nc.FlushWithContext(ctx)
}

func (b *Bus) stream(ctx context.Context) error {
	if !b.nc.IsConnected() {
		return errors.New("events: not connected to NATS")
	}
	if b.streamed.Load() {
		return nil
	}
	cfg := jetstream.StreamConfig{
		Name:       streamName,
		Subjects:   []string{streamSubjects},
		Storage:    jetstream.FileStorage,
		MaxAge:     30 * 24 * time.Hour,
		Duplicates: 2 * time.Minute,
	}
	if _, err := b.js.CreateOrUpdateStream(ctx, cfg); err != nil {
		return err
	}
	b.streamed.Store(true)
	return nil
}

func (b *Bus) Publish(ctx context.Context, e domain.Event) error {
	if err := b.stream(ctx); err != nil {
		return err
	}
	data, err := e.Encode()
	if err != nil {
		return err
	}
	_, err = b.js.Publish(ctx, e.Type, data, jetstream.WithMsgID(e.Id.String()))
	return err
}
