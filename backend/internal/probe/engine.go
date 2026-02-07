package probe

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jonty/sam/internal/config"
	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
)

// ProbeTask represents a single probe task to be executed by a worker.
type ProbeTask struct {
	ServiceID string
	ProbeType domain.ProbeType
	Target    domain.Target
	Timeout   time.Duration
}

// Engine is the core probe engine that schedules and executes probes
// using a worker pool pattern.
type Engine struct {
	scheduler  map[string]*time.Ticker // service ID -> ticker
	workerPool chan struct{}            // semaphore for limiting concurrency
	probeQueue chan ProbeTask           // task queue
	resultCh   chan domain.ProbeResult  // results from workers
	probers    map[domain.ProbeType]Prober
	eventBus   *event.Bus
	logger     *slog.Logger
	cfg        config.ProbeConfig

	mu     sync.RWMutex
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewEngine creates a new probe engine with the given configuration.
func NewEngine(cfg config.ProbeConfig, eventBus *event.Bus, logger *slog.Logger) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	return &Engine{
		scheduler:  make(map[string]*time.Ticker),
		workerPool: make(chan struct{}, cfg.WorkerCount),
		probeQueue: make(chan ProbeTask, cfg.QueueSize),
		resultCh:   make(chan domain.ProbeResult, cfg.QueueSize),
		probers:    make(map[domain.ProbeType]Prober),
		eventBus:   eventBus,
		logger:     logger,
		cfg:        cfg,
		ctx:        ctx,
		cancel:     cancel,
	}
}

// RegisterProber registers a prober implementation for its probe type.
func (e *Engine) RegisterProber(p Prober) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.probers[p.Type()] = p
	e.logger.Info("registered prober", "type", string(p.Type()))
}

// Start starts the worker pool and result processor.
// It blocks until the context is cancelled.
func (e *Engine) Start(ctx context.Context) error {
	// Wire external context cancellation to the engine's internal context.
	go func() {
		select {
		case <-ctx.Done():
			e.cancel()
		case <-e.ctx.Done():
		}
	}()

	// Start workers.
	for i := 0; i < e.cfg.WorkerCount; i++ {
		e.wg.Add(1)
		go e.worker(i)
	}

	// Start result processor.
	e.wg.Add(1)
	go e.resultProcessor()

	e.logger.Info("probe engine started",
		"workers", e.cfg.WorkerCount,
		"queue_size", e.cfg.QueueSize,
	)

	<-e.ctx.Done()
	return nil
}

// worker reads tasks from the probe queue and executes probes.
func (e *Engine) worker(id int) {
	defer e.wg.Done()

	for {
		select {
		case <-e.ctx.Done():
			return
		case task, ok := <-e.probeQueue:
			if !ok {
				return
			}

			// Acquire semaphore slot.
			select {
			case e.workerPool <- struct{}{}:
			case <-e.ctx.Done():
				return
			}

			e.mu.RLock()
			prober, exists := e.probers[task.ProbeType]
			e.mu.RUnlock()

			if !exists {
				e.logger.Warn("no prober registered for type",
					"type", string(task.ProbeType),
					"worker", id,
				)
				<-e.workerPool
				continue
			}

			timeout := task.Timeout
			if timeout == 0 {
				timeout = e.cfg.DefaultTimeout
			}

			probeCtx, cancel := context.WithTimeout(e.ctx, timeout)
			result := prober.Probe(probeCtx, task.Target)
			cancel()

			result.ServiceID = task.ServiceID

			// Release semaphore slot.
			<-e.workerPool

			// Send result.
			select {
			case e.resultCh <- result:
			case <-e.ctx.Done():
				return
			}
		}
	}
}

// resultProcessor reads probe results and publishes them on the event bus.
func (e *Engine) resultProcessor() {
	defer e.wg.Done()

	for {
		select {
		case <-e.ctx.Done():
			return
		case result, ok := <-e.resultCh:
			if !ok {
				return
			}
			e.eventBus.Publish(event.Event{
				Type:      event.EventProbeCompleted,
				Timestamp: result.Time,
				Data:      result,
			})
		}
	}
}

// AddService starts scheduling probes for the given service.
func (e *Engine) AddService(svc *domain.Service) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !svc.IsActive {
		e.logger.Debug("skipping inactive service", "service_id", svc.ID)
		return
	}

	// Stop existing scheduler if any.
	if ticker, ok := e.scheduler[svc.ID]; ok {
		ticker.Stop()
	}

	interval := svc.ProbeInterval
	if interval == 0 {
		interval = e.cfg.DefaultInterval
	}

	timeout := svc.Timeout
	if timeout == 0 {
		timeout = e.cfg.DefaultTimeout
	}

	target := buildTarget(svc)

	ticker := time.NewTicker(interval)
	e.scheduler[svc.ID] = ticker

	e.wg.Add(1)
	go func(serviceID string, probeType domain.ProbeType, target domain.Target, timeout time.Duration) {
		defer e.wg.Done()

		// Execute an immediate probe.
		e.enqueueTask(serviceID, probeType, target, timeout)

		for {
			select {
			case <-e.ctx.Done():
				return
			case _, ok := <-ticker.C:
				if !ok {
					return
				}
				e.enqueueTask(serviceID, probeType, target, timeout)
			}
		}
	}(svc.ID, svc.ProbeType, target, timeout)

	e.logger.Info("added service to probe engine",
		"service_id", svc.ID,
		"interval", interval,
		"probe_type", string(svc.ProbeType),
	)
}

// RemoveService stops scheduling probes for the given service.
func (e *Engine) RemoveService(serviceID string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if ticker, ok := e.scheduler[serviceID]; ok {
		ticker.Stop()
		delete(e.scheduler, serviceID)
		e.logger.Info("removed service from probe engine", "service_id", serviceID)
	}
}

// UpdateService updates the probe configuration for a service by
// removing and re-adding it.
func (e *Engine) UpdateService(svc *domain.Service) {
	e.RemoveService(svc.ID)
	e.AddService(svc)
}

// GracefulShutdown stops the engine and waits for in-flight probes
// to complete or the timeout to expire.
func (e *Engine) GracefulShutdown(timeout time.Duration) error {
	e.mu.Lock()
	// Stop all schedulers.
	for id, ticker := range e.scheduler {
		ticker.Stop()
		delete(e.scheduler, id)
	}
	if e.cancel != nil {
		e.cancel()
	}
	e.mu.Unlock()

	// Wait for workers to finish.
	done := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		e.logger.Info("probe engine shut down gracefully")
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("probe engine shutdown timed out after %v", timeout)
	}
}

// enqueueTask sends a probe task to the queue. Non-blocking: if the queue
// is full, the task is dropped and a warning is logged.
func (e *Engine) enqueueTask(serviceID string, probeType domain.ProbeType, target domain.Target, timeout time.Duration) {
	task := ProbeTask{
		ServiceID: serviceID,
		ProbeType: probeType,
		Target:    target,
		Timeout:   timeout,
	}

	select {
	case e.probeQueue <- task:
	default:
		e.logger.Warn("probe queue full, dropping task",
			"service_id", serviceID,
		)
	}
}

// buildTarget creates a Target from a Service's configuration.
func buildTarget(svc *domain.Service) domain.Target {
	target := domain.Target{
		Address: svc.TargetURL,
		Timeout: svc.Timeout,
	}

	if svc.HTTPConfig != nil {
		target.Method = svc.HTTPConfig.Method
		target.Headers = svc.HTTPConfig.Headers
		target.Body = svc.HTTPConfig.Body
		target.ExpectedStatus = svc.HTTPConfig.ExpectedStatus
	}

	return target
}
