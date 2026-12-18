package analytics

import (
	"context"
	"fmt"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
)

type Config struct {
	Store ports.AnalyticsStore
}

type Service struct {
	Config
}

func New(cfg Config) *Service {
	return &Service{Config: cfg}
}

func (s *Service) Get(ctx context.Context, req ports.GetAnalyticRequest) (ports.GetAnalyticResponse, error) {
	dctx, span := telemetry.NewSpan(ctx, "analytics Service: get")
	defer span.End()

	if err := errs.Validate(&req); err != nil {
		span.RecordError(err)
		return ports.GetAnalyticResponse{}, err
	}

	a, err := s.Store.Get(dctx, req.UserId.String(), req.Alias)
	if err != nil {
		span.RecordError(err)
		return ports.GetAnalyticResponse{}, fmt.Errorf("'AnalyticStatRepo.Get' failed: %w", err)
	}

	return ports.GetAnalyticResponse{Analytic: a}, nil
}

func (s *Service) GetAll(ctx context.Context, req ports.GetAnalyticsRequest) (ports.GetAnalyticsResponse, error) {
	dctx, span := telemetry.NewSpan(ctx, "analytics service: get all")
	defer span.End()

	if err := errs.Validate(&req); err != nil {
		span.RecordError(err)
		return ports.GetAnalyticsResponse{}, err
	}

	page, err := s.Store.GetAll(dctx, req.UserId.String(), req.Cursor, req.Limit)
	if err != nil {
		span.RecordError(err)
		return ports.GetAnalyticsResponse{}, err
	}

	return ports.GetAnalyticsResponse{Page: page}, nil
}
