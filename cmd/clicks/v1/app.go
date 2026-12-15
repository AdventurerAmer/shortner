package v1

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/infra"
	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/logging"
)

func Run() int {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New()
		logger.Error("failed to load config", "error", err)
		return 1
	}

	logger := cfg.NewLogger().With(slog.String("service", "clicks"))

	// analyticsRepo := analyticsrepo.NewClickHouse(
	// 	cfg.Infra.ClickHouse.Database, clickHouseCtx.Conn, ports.NewCacheStub(), time.Second)

	// reader := infra.NewKafkaReader(cfg.Infra.Kafka, workerCfg.Name, domain.ClicksTopic)
	// defer func() {
	// 	if err := reader.Close(); err != nil {
	// 		logger.Error("'reader.Close' failed", "error", err)
	// 	}
	// }()

	// consumer := brokers.NewKafkaConsumer(reader)
	// app := worker.New(&cfg.Workers.Clicks, cfg, logger)

	// onClicks := func(ctx context.Context, msg ports.ConsumerMessage) error {
	// 	dctx, span := telemetry.NewSpan(ctx, "Clicks Worker: Handle",
	// 		telemetry.StrAttr("key", msg.Key))
	// 	defer span.End()

	// 	logger := logging.Get(dctx)

	// 	logger.Info("recived event", "status", "started", "key", msg.Key)
	// 	defer logger.Info("recived event", "status", "ended", "key", msg.Key)

	// 	var event domain.ClickEvent
	// 	if err := json.Unmarshal(msg.Data, &event); err != nil {
	// 		return fmt.Errorf("'json.Unmarshal' failed: %w", err)
	// 	}

	// 	dctx, cancel := context.WithTimeout(ctx, domain.SendEventDefaultTimeout)
	// 	defer cancel()

	// 	if err := analyticsRepo.Put(dctx, event.Id, event.Alias, event.Timestamp); err != nil {
	// 		return fmt.Errorf("'analyticClicksRepo.Put' failed: %w", err)
	// 	}

	// 	return nil
	// }
	// handlers := map[ports.Consumer]ports.ConsumerHandlerFunc{
	// 	consumer: onClicks,
	// }
	// if err := app.Run(handlers); err != nil {
	// 	logger.Error("'app.Run' failed", "error", err)
	// 	return 1
	// }

	if err := run(cfg, logger); err != nil {
		logger.Error("run failed", "error", err)
		return 1
	}

	return 0
}

func run(cfg *config.Config, logger *logging.Logger) error {
	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var clickHouseCtx infra.ClickHouse

	inf, err := infra.New()
	if err != nil {
		return fmt.Errorf("infra: %w", err)
	}
	inf.BindClickHouse(cfg.Infra.ClickHouse, &clickHouseCtx)

	if err := inf.Start(sigCtx); err != nil {
		logger.Error("infrastructure connection failed", "error", err)
		return fmt.Errorf("infra: %w", err)
	}
	defer inf.Shutdown(context.Background())
	srv := web.New(logger)
	srv.AddCheck("clickhouse", clickHouseCtx.Conn.Ping)

	return srv.Run(sigCtx, ":3033", 10*time.Second)
}
