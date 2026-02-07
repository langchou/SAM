// Package api provides the HTTP server and routing for the SAM API.
package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/jonty/sam/internal/alert"
	"github.com/jonty/sam/internal/api/handler"
	"github.com/jonty/sam/internal/api/middleware"
	"github.com/jonty/sam/internal/config"
	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
	sammw "github.com/jonty/sam/internal/metrics"
	"github.com/jonty/sam/internal/status"
	samws "github.com/jonty/sam/internal/websocket"
)

// ServerDeps holds optional dependencies for the API server.
type ServerDeps struct {
	MetricsRepo      domain.MetricsRepository
	StatusTracker    *status.Tracker
	AlertRuleRepo    domain.AlertRuleRepository
	IncidentRepo     domain.IncidentRepository
	AlertEngine      *alert.Engine
	EventBus         *event.Bus
	IngestCfg        config.IngestConfig
	WSHub            *samws.Hub
	MetricsCollector *sammw.Collector
}

// Server wraps an HTTP server with application-specific setup.
type Server struct {
	httpServer *http.Server
	router     *chi.Mux
	logger     *slog.Logger
}

// NewServer creates a new API server with all routes and middleware configured.
// The optional deps parameter allows injecting metrics repository and status tracker.
func NewServer(
	cfg config.ServerConfig,
	authCfg config.AuthConfig,
	serviceRepo domain.ServiceRepository,
	userRepo domain.UserRepository,
	logger *slog.Logger,
	deps ...ServerDeps,
) *Server {
	r := chi.NewRouter()

	// Global middleware stack.
	r.Use(chimw.RealIP)
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(logger))
	r.Use(middleware.Recoverer(logger))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID", "X-API-Key"},
		ExposedHeaders:   []string{"X-Request-ID"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	// Prometheus metrics middleware (must be before any route registration).
	if len(deps) > 0 && deps[0].MetricsCollector != nil {
		r.Use(sammw.Middleware(deps[0].MetricsCollector))
	}

	// Health check (unauthenticated).
	r.Get("/health", handler.HealthCheck)
	r.Get("/healthz", handler.HealthCheck)

	// Prometheus metrics endpoint.
	if len(deps) > 0 && deps[0].MetricsCollector != nil {
		r.Handle("/metrics", promhttp.Handler())
	}

	// Create handlers.
	authHandler := handler.NewAuthHandler(userRepo, authCfg.JWTSecret, authCfg.TokenExpiry, authCfg.RefreshExpiry, logger)
	var eventBus *event.Bus
	if len(deps) > 0 {
		eventBus = deps[0].EventBus
	}
	serviceHandler := handler.NewServiceHandler(serviceRepo, eventBus, logger)
	authMiddleware := middleware.Auth(authCfg.JWTSecret)

	// Extract optional dependencies.
	var metricsHandler *handler.MetricsHandler
	var alertHandler *handler.AlertHandler
	var incidentHandler *handler.IncidentHandler
	var ingestHandler *handler.IngestHandler
	var wsHub *samws.Hub
	if len(deps) > 0 {
		if deps[0].MetricsRepo != nil && deps[0].StatusTracker != nil {
			metricsHandler = handler.NewMetricsHandler(deps[0].MetricsRepo, deps[0].StatusTracker, logger)
		}
		if deps[0].AlertRuleRepo != nil {
			alertHandler = handler.NewAlertHandler(deps[0].AlertRuleRepo, deps[0].AlertEngine, logger)
		}
		if deps[0].IncidentRepo != nil {
			incidentHandler = handler.NewIncidentHandler(deps[0].IncidentRepo, logger)
		}
		if deps[0].MetricsRepo != nil && deps[0].EventBus != nil {
			ingestHandler = handler.NewIngestHandler(deps[0].MetricsRepo, deps[0].EventBus, deps[0].IngestCfg.APIKey, logger)
		}
		if deps[0].WSHub != nil {
			wsHub = deps[0].WSHub
		}
	}

	// API v1 routes.
	r.Route("/api/v1", func(r chi.Router) {
		// Public auth routes.
		r.Route("/auth", func(r chi.Router) {
			r.Post("/register", authHandler.Register)
			r.Post("/login", authHandler.Login)
			r.Post("/refresh", authHandler.Refresh)
		})

		// Ingest endpoint (API key auth, not JWT).
		if ingestHandler != nil {
			r.Post("/ingest", ingestHandler.Ingest)
		}

		// WebSocket endpoint (JWT auth via query param).
		if wsHub != nil {
			r.Get("/ws", samws.HandleWebSocket(wsHub, authCfg.JWTSecret, logger))
		}

		// Protected routes.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)

			// Service CRUD.
			r.Route("/services", func(r chi.Router) {
				r.Get("/", serviceHandler.List)
				r.Post("/", serviceHandler.Create)
				r.Route("/{id}", func(r chi.Router) {
					r.Get("/", serviceHandler.GetByID)
					r.Put("/", serviceHandler.Update)
					r.Delete("/", serviceHandler.Delete)

					// Metrics endpoints per service.
					if metricsHandler != nil {
						r.Get("/metrics", metricsHandler.GetMetrics)
						r.Get("/uptime", metricsHandler.GetUptime)
						r.Get("/latency", metricsHandler.GetLatency)
					}

					// Alert rule endpoints per service.
					if alertHandler != nil {
						r.Post("/alerts", alertHandler.Create)
						r.Get("/alerts", alertHandler.ListByService)
					}
				})
			})

			// Alert rules by ID.
			if alertHandler != nil {
				r.Route("/alerts/{alert_id}", func(r chi.Router) {
					r.Get("/", alertHandler.GetByID)
					r.Put("/", alertHandler.Update)
					r.Delete("/", alertHandler.Delete)
				})
			}

			// Incidents.
			if incidentHandler != nil {
				r.Route("/incidents", func(r chi.Router) {
					r.Get("/", incidentHandler.List)
					r.Route("/{id}", func(r chi.Router) {
						r.Get("/", incidentHandler.GetByID)
						r.Post("/acknowledge", incidentHandler.Acknowledge)
						r.Post("/resolve", incidentHandler.Resolve)
						r.Post("/notes", incidentHandler.AddNote)
					})
				})
			}

			// Dashboard.
			if metricsHandler != nil {
				r.Get("/dashboard/overview", metricsHandler.DashboardOverview)
			}
		})
	})

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Port),
		Handler:      r,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  60 * time.Second,
	}

	return &Server{
		httpServer: srv,
		router:     r,
		logger:     logger,
	}
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe() error {
	s.logger.Info("starting HTTP server", "addr", s.httpServer.Addr)
	if err := s.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("HTTP server error: %w", err)
	}
	return nil
}

// Shutdown gracefully stops the HTTP server within the given timeout.
func (s *Server) Shutdown(timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	s.logger.Info("shutting down HTTP server", "timeout", timeout)
	if err := s.httpServer.Shutdown(ctx); err != nil {
		return fmt.Errorf("HTTP server shutdown: %w", err)
	}
	return nil
}

// Router returns the chi router for testing purposes.
func (s *Server) Router() *chi.Mux {
	return s.router
}
