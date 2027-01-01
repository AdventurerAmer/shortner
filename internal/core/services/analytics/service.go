package analytics

import (
	"context"
	"fmt"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
)

type Service struct {
	Store ports.AnalyticsStore
}

func New(store ports.AnalyticsStore) *Service {
	return &Service{Store: store}
}

func (s *Service) Get(ctx context.Context, req ports.GetAnalyticRequest) (ports.GetAnalyticResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.GetAnalyticResponse{}, err
	}

	a, err := s.Store.Get(ctx, req.UserId.String(), req.Alias)
	if err != nil {
		return ports.GetAnalyticResponse{}, fmt.Errorf("get analytic: %w", err)
	}

	return ports.GetAnalyticResponse{Analytic: a}, nil
}

func (s *Service) GetAll(ctx context.Context, req ports.GetAnalyticsRequest) (ports.GetAnalyticsResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.GetAnalyticsResponse{}, err
	}

	page, err := s.Store.GetAll(ctx, req.UserId.String(), req.Cursor, req.Limit)
	if err != nil {
		return ports.GetAnalyticsResponse{}, fmt.Errorf("get analytics: %w", err)
	}

	return ports.GetAnalyticsResponse{Page: page}, nil
}
