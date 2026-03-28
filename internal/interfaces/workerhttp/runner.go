package workerhttp

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"
)

type Executor func(context.Context) (any, error)

type Status struct {
	Service           string     `json:"service"`
	State             string     `json:"state"`
	StartedAt         time.Time  `json:"started_at"`
	IntervalSeconds   int        `json:"interval_seconds"`
	LastRunStartedAt  *time.Time `json:"last_run_started_at,omitempty"`
	LastRunFinishedAt *time.Time `json:"last_run_finished_at,omitempty"`
	LastDurationMs    int64      `json:"last_duration_ms"`
	LastError         string     `json:"last_error,omitempty"`
	SuccessCount      int        `json:"success_count"`
	FailureCount      int        `json:"failure_count"`
	LastResult        any        `json:"last_result,omitempty"`
}

type Runner struct {
	name     string
	addr     string
	interval time.Duration
	execute  Executor
	logger   *log.Logger

	mu     sync.RWMutex
	status Status
}

func New(name, addr string, interval time.Duration, execute Executor, logger *log.Logger) *Runner {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	if logger == nil {
		logger = log.Default()
	}

	now := time.Now().UTC()
	return &Runner{
		name:     name,
		addr:     addr,
		interval: interval,
		execute:  execute,
		logger:   logger,
		status: Status{
			Service:         name,
			State:           "starting",
			StartedAt:       now,
			IntervalSeconds: int(interval / time.Second),
		},
	}
}

func (r *Runner) Run(ctx context.Context) error {
	server := &http.Server{
		Addr:              r.addr,
		Handler:           r.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	r.runOnce(ctx)
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return server.Shutdown(shutdownCtx)
		case err, ok := <-serverErr:
			if ok && err != nil {
				return err
			}
			return nil
		case <-ticker.C:
			r.runOnce(ctx)
		}
	}
}

func (r *Runner) runOnce(parent context.Context) {
	startedAt := time.Now().UTC()

	r.mu.Lock()
	r.status.State = "running"
	r.status.LastRunStartedAt = &startedAt
	r.status.LastError = ""
	r.mu.Unlock()

	result, err := r.execute(parent)
	finishedAt := time.Now().UTC()
	duration := finishedAt.Sub(startedAt).Milliseconds()

	r.mu.Lock()
	defer r.mu.Unlock()

	r.status.LastRunFinishedAt = &finishedAt
	r.status.LastDurationMs = duration
	r.status.LastResult = result

	if err != nil {
		r.status.State = "degraded"
		r.status.LastError = err.Error()
		r.status.FailureCount++
		r.logger.Printf("%s run failed: %v", r.name, err)
		return
	}

	r.status.State = "idle"
	r.status.SuccessCount++
	r.logger.Printf("%s run completed in %dms", r.name, duration)
}

func (r *Runner) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", r.handleHealth)
	mux.HandleFunc("/api/status", r.handleStatus)
	return mux
}

func (r *Runner) handleHealth(w http.ResponseWriter, _ *http.Request) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": r.status.Service,
		"state":   r.status.State,
	})
}

func (r *Runner) handleStatus(w http.ResponseWriter, _ *http.Request) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	writeJSON(w, http.StatusOK, r.status)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write json failed: %v", err)
	}
}
