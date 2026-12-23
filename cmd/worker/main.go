package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/clickhouse"
	"github.com/AdventurerAmer/shortner/internal/platform/nats"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
	analyticsstore "github.com/AdventurerAmer/shortner/internal/stores/analytics"
	"github.com/AdventurerAmer/shortner/logging"
)

var version = "unknown"

func main() {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := cfg.NewLogger().With(
		slog.String("service", "worker"),
		slog.String("version", version),
	)

	if err := run(cfg, logger); err != nil {
		logger.Error("run failed", "error", err)
		os.Exit(1)
	}
}

func run(cfg *config.Config, logger *logging.Logger) error {
	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	conn, err := clickhouse.Connect(sigCtx, cfg.Infra.ClickHouse.URL)
	if err != nil {
		return fmt.Errorf("clickhouse: %w", err)
	}
	defer func() { _ = conn.Close() }()

	bus, err := nats.Connect(cfg.Infra.Nats.URL, "worker", logger)
	if err != nil {
		return err
	}
	defer bus.Close()

	store := analyticsstore.NewClickHouse(conn, ports.NewCacheStub(), 5*time.Second)

	srv := web.New(logger)
	srv.AddCheck("clickhouse", conn.Ping)
	srv.AddCheck("nats", bus.Ping)

	h := newHandler(store)

	srv.Go("redirected consumer", nats.NewConsumer(
		bus, newProcessedEvents(), "redirected", domain.RedirectedV1, h.onRedirected, logger,
	).Run)

	return srv.Run(sigCtx, ":3033", 10*time.Second)
}

type processedEvents struct{}

func newProcessedEvents() *processedEvents {
	return &processedEvents{}
}

func (p *processedEvents) Process(ctx context.Context, consumer string, eventId uuid.UUID) (bool, error) {
	return true, nil
}

func (p *processedEvents) WithTx(ctx context.Context, do func(ctx context.Context) error) error {
	return do(ctx)
}
