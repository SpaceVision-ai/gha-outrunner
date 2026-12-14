package outrunner

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/actions/scaleset"
	"github.com/actions/scaleset/listener"
	"github.com/google/uuid"
)

// ScaleSetClient is the subset of scaleset.Client that Scaler uses.
// Extracted as an interface for testability.
type ScaleSetClient interface {
	GenerateJitRunnerConfig(ctx context.Context, setting *scaleset.RunnerScaleSetJitRunnerSetting, scaleSetID int) (*scaleset.RunnerScaleSetJitRunnerConfig, error)
	RemoveRunner(ctx context.Context, runnerID int64) error
}

// Scaler implements listener.Scaler by provisioning real runner environments.
// Each runner gets its own goroutine that manages the full lifecycle:
// provisioning, waiting for job completion, stopping, and deregistration.
type Scaler struct {
	logger      *slog.Logger
	client      ScaleSetClient
	scaleSetID  int
	maxRunners  int
	namePrefix  string
	runner      *RunnerConfig
	provisioner Provisioner

	mu        sync.Mutex
	runners   map[string]*RunnerState
	requested int // latest desired count from GitHub

	lifecycleCtx    context.Context
	lifecycleCancel context.CancelFunc
	wg              sync.WaitGroup
}

var _ listener.Scaler = (*Scaler)(nil)

func NewScaler(logger *slog.Logger, client ScaleSetClient, scaleSetID, maxRunners int, namePrefix string, runner *RunnerConfig, prov Provisioner) *Scaler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Scaler{
		logger:          logger,
		client:          client,
		scaleSetID:      scaleSetID,
		maxRunners:      maxRunners,
		namePrefix:      namePrefix,
		runner:          runner,
		provisioner:     prov,
		runners:         make(map[string]*RunnerState),
		lifecycleCtx:    ctx,
		lifecycleCancel: cancel,
	}
}

func (s *Scaler) HandleDesiredRunnerCount(ctx context.Context, count int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.requested = count
	s.logger.Debug("Desired runner count",
		slog.Int("requested", count),
		slog.Int("target", min(s.maxRunners, count)),
		slog.Int("current", s.activeRunners()),
	)

	err := s.scale(ctx)
	return s.activeRunners(), err
}

// scale spawns runners until the active ones meet the requested count, but
// never past maxRunners live instances: a Stopping runner frees its job slot
// yet still holds its container or VM until removed. Caller must hold s.mu.
func (s *Scaler) scale(ctx context.Context) error {
	need := min(s.maxRunners, s.requested) - s.activeRunners()
	room := s.maxRunners - len(s.runners)

	for range min(need, room) {
		name := fmt.Sprintf("%s-%s", s.namePrefix, uuid.NewString()[:8])

		jit, err := s.client.GenerateJitRunnerConfig(ctx,
			&scaleset.RunnerScaleSetJitRunnerSetting{Name: name},
			s.scaleSetID,
		)
		if err != nil {
			return fmt.Errorf("generate JIT config: %w", err)
		}

		state := &RunnerState{
			Name:      name,
			RunnerID:  jit.Runner.ID,
			Phase:     RunnerProvisioning,
			CreatedAt: time.Now(),
			done:      make(chan struct{}),
		}
		s.runners[name] = state

		req := &RunnerRequest{
			Name:      name,
			JITConfig: jit.EncodedJITConfig,
			Runner:    s.runner,
		}

		s.logger.Info("Spawning runner",
			slog.String("name", name),
			slog.Int("runnerID", state.RunnerID),
		)

		s.wg.Add(1)
		go s.runRunnerLifecycle(state, req)
	}

	return nil
}

// activeRunners counts runners that can still take or are running a job.
// Caller must hold s.mu.
func (s *Scaler) activeRunners() int {
	n := 0
	for _, state := range s.runners {
		if state.Phase != RunnerStopping {
			n++
		}
	}
	return n
}

func (s *Scaler) HandleJobStarted(ctx context.Context, jobInfo *scaleset.JobStarted) error {
	s.mu.Lock()
	state, exists := s.runners[jobInfo.RunnerName]
	if exists && state.Phase != RunnerStopping {
		state.Phase = RunnerRunning
	}
	s.mu.Unlock()

	s.logger.Info("Job started",
		slog.String("runnerName", jobInfo.RunnerName),
		slog.Int64("requestId", jobInfo.RunnerRequestID),
	)
	return nil
}

func (s *Scaler) HandleJobCompleted(ctx context.Context, jobInfo *scaleset.JobCompleted) error {
	s.logger.Info("Job completed",
		slog.String("runnerName", jobInfo.RunnerName),
		slog.String("result", jobInfo.Result),
	)

	s.mu.Lock()
	state, exists := s.runners[jobInfo.RunnerName]
	if exists && state.Phase != RunnerStopping {
		state.Phase = RunnerStopping
		// The finished job no longer counts as assigned. Without this, a runner
		// removed before the next desired count would be refilled from a stale
		// one. Only the first completion counts, so duplicates cannot under-spawn.
		s.requested = max(s.requested-1, 0)
	}
	s.mu.Unlock()

	if exists {
		state.SignalDone()
	}

	return nil
}

// Shutdown cancels all runner goroutines and waits for them to finish.
func (s *Scaler) Shutdown(ctx context.Context) {
	s.lifecycleCancel()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		s.logger.Info("All runners shut down")
	case <-ctx.Done():
		s.logger.Warn("Shutdown timed out, some runners may not be fully cleaned up")
	}
}

// RunnerSnapshot is a point-in-time copy of a runner's state, safe to read
// without holding the scaler's mutex.
type RunnerSnapshot struct {
	Name      string
	RunnerID  int
	Phase     RunnerPhase
	CreatedAt time.Time
	StartedAt time.Time
}

// Runners returns a snapshot of current runner states.
func (s *Scaler) Runners() []RunnerSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()

	snapshots := make([]RunnerSnapshot, 0, len(s.runners))
	for _, state := range s.runners {
		snapshots = append(snapshots, RunnerSnapshot{
			Name:      state.Name,
			RunnerID:  state.RunnerID,
			Phase:     state.Phase,
			CreatedAt: state.CreatedAt,
			StartedAt: state.StartedAt,
		})
	}
	return snapshots
}

// runRunnerLifecycle manages the full lifecycle of a single runner.
// Runs in its own goroutine. Handles provisioning, waiting, stopping,
// deregistration, and map cleanup.
func (s *Scaler) runRunnerLifecycle(state *RunnerState, req *RunnerRequest) {
	defer s.wg.Done()

	name := state.Name

	// 1. Provision
	if err := s.provisioner.Start(s.lifecycleCtx, req); err != nil {
		s.logger.Error("Failed to start runner",
			slog.String("name", name),
			slog.String("error", err.Error()),
		)
		s.deregisterRunner(name, state.RunnerID)
		// No refill: retrying a failing provisioner here would loop.
		s.removeRunner(name, false)
		return
	}

	s.mu.Lock()
	switch state.Phase {
	case RunnerProvisioning:
		state.Phase = RunnerIdle
		s.logger.Info("Runner provisioned", slog.String("name", name))
	case RunnerRunning:
		// HandleJobStarted arrived during provisioning
		s.logger.Info("Runner provisioned (job already assigned)", slog.String("name", name))
	default:
		// HandleJobCompleted arrived during provisioning; stays Stopping
		s.logger.Info("Runner provisioned (job already completed)", slog.String("name", name))
	}
	state.StartedAt = time.Now()
	s.mu.Unlock()

	// 2. Wait for completion signal or shutdown
	select {
	case <-state.done:
		s.logger.Debug("Runner signaled done", slog.String("name", name))
	case <-s.lifecycleCtx.Done():
		s.logger.Debug("Runner shutdown requested", slog.String("name", name))
	}

	// 3. Stop
	s.mu.Lock()
	state.Phase = RunnerStopping
	s.mu.Unlock()

	s.logger.Info("Stopping runner", slog.String("name", name))
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer stopCancel()
	if err := s.provisioner.Stop(stopCtx, name); err != nil {
		s.logger.Error("Failed to stop runner",
			slog.String("name", name),
			slog.String("error", err.Error()),
		)
	}

	// 4. Deregister from GitHub
	s.deregisterRunner(name, state.RunnerID)

	s.removeRunner(name, true)
}

// removeRunner frees the runner's instance slot and, when refill is set and
// the scaler is not shutting down, spawns any runner that was waiting for it.
// Must run before the lifecycle's wg.Done so a spawn cannot race Shutdown.
func (s *Scaler) removeRunner(name string, refill bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.runners, name)

	// Shutdown may cancel lifecycleCtx after this check, while scale waits on
	// GenerateJitRunnerConfig. That is harmless: the new runner's Start fails on
	// the canceled context and it is deregistered without refill, and
	// Shutdown's wg.Wait already covers this goroutine.
	if !refill || s.lifecycleCtx.Err() != nil {
		return
	}
	if err := s.scale(s.lifecycleCtx); err != nil {
		s.logger.Error("Failed to refill runner slot",
			slog.String("error", err.Error()),
		)
	}
}

func (s *Scaler) deregisterRunner(name string, runnerID int) {
	if runnerID == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.client.RemoveRunner(ctx, int64(runnerID)); err != nil {
		s.logger.Warn("Failed to deregister runner",
			slog.String("name", name),
			slog.Int("runnerID", runnerID),
			slog.String("error", err.Error()),
		)
	}
}
