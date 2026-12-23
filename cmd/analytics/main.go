package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/core/services/analytics"
	"github.com/AdventurerAmer/shortner/internal/core/services/auth"
	analyicsdb "github.com/AdventurerAmer/shortner/internal/db/analytics"
	"github.com/AdventurerAmer/shortner/internal/platform/clickhouse"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
	"github.com/AdventurerAmer/shortner/internal/platform/web"
	analyticsstore "github.com/AdventurerAmer/shortner/internal/stores/analytics"
	"github.com/AdventurerAmer/shortner/logging"
)

var version = "unkown"

func main() {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := cfg.NewLogger().With(slog.String("service", "analytics"))

	if err := run(cfg, logger); err != nil {
		logger.Error("run failed", "error", err)
		os.Exit(1)
	}
}

func run(cfg *config.Config, logger *logging.Logger) error {
	stopTelemetry, err := telemetry.Setup(context.Background(), telemetry.Options{
		Service: "analytics",
		Version: version,
		Env:     cfg.Env,
	})
	defer func() { _ = stopTelemetry(context.Background()) }()

	pubKey, err := auth.ReadPublicKey("./secrets/auth/ed25519.pub.pem")
	if err != nil {
		return fmt.Errorf("read auth public private key: %w", err)
	}

	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	conn, err := clickhouse.Connect(sigCtx, cfg.Infra.ClickHouse.URL)
	if err != nil {
		return fmt.Errorf("click house: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if err := clickhouse.Migrate(cfg.Infra.ClickHouse.URL, analyicsdb.Migrations); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	store := analyticsstore.NewClickHouse(conn, ports.NewCacheStub(), 5*time.Minute)

	service := analytics.New(analytics.Config{Store: store})

	srv := web.New(logger)
	srv.AddCheck("clickhouse", conn.Ping)

	srv.Use(web.Routes())
	srv.Use(web.Observe())
	srv.Use(web.RequestId())
	srv.Use(web.Logging())
	srv.Use(web.Recover(cfg.Env))
	srv.Use(web.Timeout(2 * time.Second))
	srv.Use(web.Authed(auth.NewVerifier(pubKey)))

	h := newHandlers(service)
	srv.Handle("GET /v1/analytic/{alias}", h.getAnalytic)
	srv.Handle("GET /v1/analytics", h.getAnalytics)

	return srv.Run(sigCtx, ":3031", 10*time.Second)
}
