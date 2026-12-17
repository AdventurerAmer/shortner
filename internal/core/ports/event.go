package ports

import (
	"context"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/google/uuid"
)

type Bus interface {
	Publish(ctx context.Context, e domain.Event) error
}

type OutboxStore interface {
	Add(ctx context.Context, e domain.Event) error
	WaitForNotification(ctx context.Context, wake chan<- struct{}) error
	Claim(ctx context.Context, count int) ([]domain.Event, error)
	Publish(ctx context.Context, eventIds []uuid.UUID) error
	WithTx(ctx context.Context, do func(ctx context.Context) error) error
}

type ProcessedEventsStore interface {
	Process(ctx context.Context, consumer string, eventId uuid.UUID) (bool, error)
	WithTx(ctx context.Context, do func(ctx context.Context) error) error
}

type busStub struct {
}

func NewBusStub() Bus {
	return &busStub{}
}

func (b *busStub) Publish(ctx context.Context, e domain.Event) error {
	return nil
}
