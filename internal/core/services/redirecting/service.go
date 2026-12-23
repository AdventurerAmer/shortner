package redirecting

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/google/uuid"
)

type Config struct {
	Store ports.URLMappingsStore
	Bus   ports.Bus
}

type Service struct {
	Config
}

func New(cfg Config) *Service {
	return &Service{Config: cfg}
}

func (s *Service) Redirect(ctx context.Context, req ports.RedirectRequest) (ports.RedirectResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.RedirectResponse{}, fmt.Errorf("validation failed: %w", err)
	}

	mapping, err := s.Store.Get(ctx, req.Alias)
	if err != nil {
		return ports.RedirectResponse{}, fmt.Errorf("'URLMappingRepo.Get' failed: %w", err)
	}
	resp := ports.RedirectResponse{LongURL: mapping.LongURL}

	e, err := domain.NewURedirectedV1(mapping.UserId, mapping.Alias)
	if err == nil {
		go func(e domain.Event) {
			pctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			e.Id, err = uuid.NewV7()
			if err != nil {
				slog.WarnContext(pctx, "publish redirect: %w", "error", err)
			}

			if err := s.Bus.Publish(pctx, e); err != nil {
				slog.WarnContext(pctx, "publish redirect: %w", "error", err)
			}
		}(e)
	}

	return resp, nil
}
