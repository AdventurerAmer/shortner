package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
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

func Connect(url, service string, logger *slog.Logger) (*Bus, error) {
	nc, err := nats.Connect(url,
		nats.Name(service),
		nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(-1),
		nats.ReconnectBufSize(-1),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			logger.Warn("nats: disconnected", "err", err)
		}),
		nats.ReconnectHandler(func(c *nats.Conn) { logger.Info("nats: connected again") }),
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

func (b *Bus) publish(ctx context.Context, e Event) error {
	if err := b.stream(ctx); err != nil {
		return err
	}
	data, err := e.encode()
	if err != nil {
		return err
	}
	_, err = b.js.Publish(ctx, e.Type, data, jetstream.WithMsgID(e.Id.String()))
	return err
}

type Event struct {
	Id        uuid.UUID `json:"id"`
	Type      string    `json:"type"`
	UserId    uuid.UUID `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
	Payload   []byte    `json:"payload"`
}

func (e Event) encode() ([]byte, error) {
	return json.Marshal(e)
}

func Decode(data []byte) (Event, error) {
	var e Event
	if err := json.Unmarshal(data, &e); err != nil {
		return Event{}, err
	}
	return e, nil
}
