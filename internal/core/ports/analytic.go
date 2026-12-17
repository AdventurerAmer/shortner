package ports

import (
	"context"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
)

type AnalyticsStore interface {
	Put(ctx context.Context, eventId, alias string, createdAt time.Time) error
	Get(ctx context.Context, alias string) (*domain.Analytic, error)
}

type AnalyticsService interface {
	Get(ctx context.Context, req GetAnalyticRequest) (GetAnalyticResponse, error)
}

type GetAnalyticRequest struct {
	Alias string `json:"alias" validate:"required,len=13"`
}

type GetAnalyticResponse struct {
	Analytic *domain.Analytic `json:"analytic"`
}
