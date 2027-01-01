package redirecting

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
)

type Service struct {
	Store ports.URLMappingsStore
	Bus   ports.Bus

	wg          sync.WaitGroup
	workerCount int
	workSize    int
	work        chan domain.Event
}

func New(
	store ports.URLMappingsStore,
	bus ports.Bus,
	workerCount int,
	workSize int) (*Service, func()) {
	srv := &Service{
		Store:       store,
		Bus:         bus,
		workerCount: workerCount,
		workSize:    workSize,
		work:        make(chan domain.Event, workSize),
	}
	for range workerCount {
		srv.wg.Go(srv.worker)
	}
	return srv, func() {
		close(srv.work)
		srv.wg.Wait()
	}
}

func (s *Service) Redirect(ctx context.Context, req ports.RedirectRequest) (ports.RedirectResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.RedirectResponse{}, err
	}

	m, err := s.Store.Get(ctx, req.Alias)
	if err != nil {
		return ports.RedirectResponse{}, fmt.Errorf("get mapping: %w", err)
	}
	resp := ports.RedirectResponse{LongURL: m.LongURL}

	e, err := domain.NewRedirectedV1(m.UserId, m.Alias)
	if err != nil {
		slog.WarnContext(ctx, "create redirect event", "error", err)
	} else {
		e.TraceContent = telemetry.Carry(ctx)
		go func(e domain.Event) {
			s.work <- e
		}(e)
	}

	return resp, nil
}

func (s *Service) worker() {
	for e := range s.work {
		ctx := telemetry.Extract(context.Background(), e.TraceContent)

		var err error
		for range 5 {
			if err = s.publish(ctx, e); err == nil {
				break
			}
		}
		if err != nil {
			slog.WarnContext(ctx, "publish redirect event", "error", err)
		}
	}
}

func (s *Service) publish(ctx context.Context, e domain.Event) error {
	dctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()

	return s.Bus.Publish(dctx, e)
}
