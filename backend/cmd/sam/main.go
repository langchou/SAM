// Package main is the entry point for the SAM API server.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"

	"github.com/jonty/sam/internal/alert"
	"github.com/jonty/sam/internal/api"
	"github.com/jonty/sam/internal/config"
	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
	"github.com/jonty/sam/internal/metrics"
	"github.com/jonty/sam/internal/notify"
	"github.com/jonty/sam/internal/probe"
	"github.com/jonty/sam/internal/status"
	"github.com/jonty/sam/internal/storage/postgres"
	"github.com/jonty/sam/internal/storage/timescale"
	samws "github.com/jonty/sam/internal/websocket"
)

func main() {
	// Set up structured logger.
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Load configuration.
	cfg, err := config.Load("config.yaml")
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	// Initialize database connection pool.
	ctx := context.Background()
	pool, err := postgres.NewPool(
		ctx,
		cfg.Database.URL,
		cfg.Database.MaxOpenConns,
		cfg.Database.MaxIdleConns,
	)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	logger.Info("connected to database")

	// Run database migrations.
	migrationsDir := "migrations"
	if _, err := os.Stat(migrationsDir); os.IsNotExist(err) {
		migrationsDir = "/migrations" // Docker image path
	}
	if err := postgres.Migrate(ctx, pool, migrationsDir, logger); err != nil {
		logger.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}

	// Initialize Redis client.
	redisOpts, err := redis.ParseURL(cfg.Redis.URL)
	if err != nil {
		logger.Error("failed to parse Redis URL", "error", err)
		os.Exit(1)
	}
	redisOpts.PoolSize = cfg.Redis.PoolSize
	rdb := redis.NewClient(redisOpts)
	defer rdb.Close()

	if err := rdb.Ping(ctx).Err(); err != nil {
		logger.Warn("Redis not available, status tracking disabled", "error", err)
	} else {
		logger.Info("connected to Redis")
	}

	// Initialize repositories.
	serviceRepo := postgres.NewServiceRepository(pool)
	userRepo := postgres.NewUserRepository(pool)
	alertRuleRepo := postgres.NewAlertRuleRepository(pool)
	incidentRepo := postgres.NewIncidentRepository(pool)

	// TimescaleDB shares the same pool as PostgreSQL.
	metricsRepo := timescale.NewMetricsRepository(pool)

	// Create event bus.
	eventBus := event.NewBus(1024)
	defer eventBus.Close()

	// Create probe engine.
	probeEngine := probe.NewEngine(cfg.Probe, eventBus, logger)
	probeEngine.RegisterProber(probe.NewHTTPProber(cfg.Probe.DefaultTimeout))
	probeEngine.RegisterProber(probe.NewTCPProber(cfg.Probe.DefaultTimeout))
	probeEngine.RegisterProber(probe.NewICMPProber(cfg.Probe.DefaultTimeout, 3))
	probeEngine.RegisterProber(probe.NewDNSProber(cfg.Probe.DefaultTimeout))

	// Create metrics batch writer.
	metricsWriter := timescale.NewWriter(
		metricsRepo,
		cfg.Ingest.BatchSize,
		cfg.Ingest.FlushInterval,
		logger,
	)

	// Create status tracker.
	statusTracker := status.NewTracker(rdb, eventBus, logger)

	// Create alert engine components.
	alertStateMachine := alert.NewStateMachine(rdb, incidentRepo, logger)
	notifierRegistry := alert.NewNotifierRegistry(logger)
	notifierRegistry.Register(alert.NewWebhookNotifier(logger))
	notifierRegistry.Register(notify.NewDingTalkNotifier(logger))
	notifierRegistry.Register(notify.NewFeishuNotifier(logger))
	alertEngine := alert.NewEngine(cfg.Alert, alertStateMachine, notifierRegistry, eventBus, logger)

	// Load alert rules from DB and add to engine.
	alertRules, err := alertRuleRepo.ListByService(ctx, "")
	if err != nil {
		logger.Warn("failed to load alert rules, loading per-service", "error", err)
	}
	// ListByService with empty string may not work; load rules for all services.
	if alertRules == nil {
		// Load services first, then rules for each.
		allServices, _, svcErr := serviceRepo.List(ctx, domain.ServiceFilter{Limit: 10000})
		if svcErr == nil {
			for _, svc := range allServices {
				rules, rErr := alertRuleRepo.ListByService(ctx, svc.ID)
				if rErr != nil {
					logger.Error("failed to load alert rules for service", "error", rErr, "service_id", svc.ID)
					continue
				}
				for _, rule := range rules {
					alertEngine.AddRule(rule)
				}
			}
		}
	} else {
		for _, rule := range alertRules {
			alertEngine.AddRule(rule)
		}
	}

	// Subscribe metrics writer to probe completed events.
	probeResultCh := eventBus.Subscribe(event.EventProbeCompleted)
	go func() {
		for evt := range probeResultCh {
			if result, ok := evt.Data.(domain.ProbeResult); ok {
				metricsWriter.Write(&result)
			}
		}
	}()

	// Create WebSocket hub.
	wsHub := samws.NewHub(eventBus, logger)

	// Create Prometheus metrics collector.
	metricsCollector := metrics.NewCollector(nil, eventBus, logger)

	// Create data retention manager.
	retentionExecutor := timescale.NewPgRetentionExecutor(pool)
	retentionManager := timescale.NewRetentionManager(retentionExecutor, cfg.Retention, logger)

	// Create HTTP server with all dependencies.
	srv := api.NewServer(cfg.Server, cfg.Auth, serviceRepo, userRepo, logger, api.ServerDeps{
		MetricsRepo:      metricsRepo,
		StatusTracker:    statusTracker,
		AlertRuleRepo:    alertRuleRepo,
		IncidentRepo:     incidentRepo,
		AlertEngine:      alertEngine,
		EventBus:         eventBus,
		IngestCfg:        cfg.Ingest,
		WSHub:            wsHub,
		MetricsCollector: metricsCollector,
	})

	// Load services and add to probe engine.
	services, _, err := serviceRepo.List(ctx, domain.ServiceFilter{Limit: 10000})
	if err != nil {
		logger.Error("failed to load services", "error", err)
	} else {
		for _, svc := range services {
			if svc.IsActive {
				probeEngine.AddService(svc)
			}
		}
		logger.Info("loaded services into probe engine", "count", len(services))
	}

	// Subscribe to service lifecycle events so the probe engine stays in sync.
	svcCreatedCh := eventBus.Subscribe(event.EventServiceCreated)
	svcUpdatedCh := eventBus.Subscribe(event.EventServiceUpdated)
	svcDeletedCh := eventBus.Subscribe(event.EventServiceDeleted)
	go func() {
		for evt := range svcCreatedCh {
			if svc, ok := evt.Data.(*domain.Service); ok {
				probeEngine.AddService(svc)
				logger.Info("probe engine: added new service", "service_id", svc.ID)
			}
		}
	}()
	go func() {
		for evt := range svcUpdatedCh {
			if svc, ok := evt.Data.(*domain.Service); ok {
				probeEngine.UpdateService(svc)
				logger.Info("probe engine: updated service", "service_id", svc.ID)
			}
		}
	}()
	go func() {
		for evt := range svcDeletedCh {
			if id, ok := evt.Data.(string); ok {
				probeEngine.RemoveService(id)
				logger.Info("probe engine: removed service", "service_id", id)
			}
		}
	}()

	// Set up graceful shutdown context.
	ctx, cancel := context.WithCancel(context.Background())

	g, gCtx := errgroup.WithContext(ctx)

	// Start probe engine.
	g.Go(func() error {
		return probeEngine.Start(gCtx)
	})

	// Start metrics writer.
	g.Go(func() error {
		return metricsWriter.Run(gCtx)
	})

	// Start status tracker.
	g.Go(func() error {
		return statusTracker.Run(gCtx)
	})

	// Start alert engine.
	g.Go(func() error {
		return alertEngine.Run(gCtx)
	})

	// Start WebSocket hub.
	g.Go(func() error {
		wsHub.Run()
		return nil
	})

	// Start Prometheus metrics collector (subscribes to event bus).
	g.Go(func() error {
		return metricsCollector.Run(gCtx)
	})

	// Start data retention manager.
	g.Go(func() error {
		return retentionManager.Run(gCtx)
	})

	// Start HTTP server.
	g.Go(func() error {
		return srv.ListenAndServe()
	})

	// Wait for shutdown signal.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-quit:
		logger.Info("received shutdown signal", "signal", sig.String())
	case <-gCtx.Done():
		logger.Info("context cancelled")
	}

	// Graceful shutdown sequence.
	logger.Info("shutting down...")

	// 1. Stop accepting new HTTP requests.
	if err := srv.Shutdown(30 * time.Second); err != nil {
		logger.Error("server shutdown error", "error", err)
	}

	// 2. Stop probe engine (drains queue, waits for in-flight probes).
	if err := probeEngine.GracefulShutdown(10 * time.Second); err != nil {
		logger.Error("probe engine shutdown error", "error", err)
	}

	// 3. Stop WebSocket hub.
	wsHub.Stop()

	// 4. Cancel context to stop remaining components.
	cancel()

	if err := g.Wait(); err != nil {
		logger.Error("shutdown error", "error", err)
	}

	logger.Info("server stopped")
}
