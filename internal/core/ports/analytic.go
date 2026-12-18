package ports

import (
	"context"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/google/uuid"
)

type AnalyticsStore interface {
	Put(ctx context.Context, eventId, userId, alias string) error
	Get(ctx context.Context, userId, alias string) (*domain.Analytic, error)
	GetAll(ctx context.Context, userId, cursor string, limit int) (*domain.Page[domain.Analytic], error)
}

type AnalyticsService interface {
	Get(ctx context.Context, req GetAnalyticRequest) (GetAnalyticResponse, error)
	GetAll(ctx context.Context, req GetAnalyticsRequest) (GetAnalyticsResponse, error)
}

type GetAnalyticRequest struct {
	UserId uuid.UUID `json:"userId" validate:"required,uuid"`
	Alias  string    `json:"alias" validate:"required,len=13"`
}

type GetAnalyticResponse struct {
	Analytic *domain.Analytic `json:"analytic"`
}

type GetAnalyticsRequest struct {
	UserId uuid.UUID `json:"userId" validate:"required,uuid"`
	Cursor string    `json:"cursor"`
	Limit  int       `json:"limit"`
}

type GetAnalyticsResponse struct {
	Page *domain.Page[domain.Analytic] `json:"page"`
}
