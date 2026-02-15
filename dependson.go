// Package dependson orchestrates external processes for integration tests.
//
// It reads a JSON config declaring services and their dependencies,
// starts them in topological order with process group isolation,
// waits for readiness, and kills everything on cleanup.
package dependson

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Manager holds parsed config and manages dependency lifecycle.
type Manager struct {
	cfg     *config
	baseDir string
	pm      *procManager
}

// MustLoad parses a dependencies.json file and panics on error.
func MustLoad(path string) *Manager {
	m, err := Load(path)
	if err != nil {
		panic(fmt.Sprintf("dependson: %v", err))
	}
	return m
}

// Load parses a dependencies.json file.
func Load(path string) (*Manager, error) {
	cfg, err := loadConfig(path)
	if err != nil {
		return nil, err
	}
	return &Manager{
		cfg:     cfg,
		baseDir: filepath.Dir(path),
		pm:      newProcManager(),
	}, nil
}

// MustParse parses inline JSON config bytes and panics on error.
func MustParse(data []byte) *Manager {
	m, err := Parse(data)
	if err != nil {
		panic(fmt.Sprintf("dependson: %v", err))
	}
	return m
}

// Parse parses inline JSON config bytes.
// Base directory defaults to the current working directory.
func Parse(data []byte) (*Manager, error) {
	cfg, err := parseConfig(data)
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("getting cwd: %w", err)
	}
	return &Manager{
		cfg:     cfg,
		baseDir: cwd,
		pm:      newProcManager(),
	}, nil
}

// Run starts the named targets, runs the test suite, then kills everything.
// Returns the exit code from m.Run().
func (mgr *Manager) Run(m *testing.M, targets ...string) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := mgr.Start(ctx, targets...); err != nil {
		slog.Error("failed to start dependencies", "error", err)
		mgr.Stop()
		return 1
	}

	code := m.Run()
	mgr.Stop()
	return code
}

// Start resolves the DAG and starts all dependencies for the named targets.
// It blocks until all dependencies report ready or an error occurs.
func (mgr *Manager) Start(ctx context.Context, targets ...string) error {
	layers, err := resolveLayers(mgr.cfg, targets...)
	if err != nil {
		return err
	}

	// Pre-create pipes for inter-target FD wiring.
	if err := mgr.pm.pipes.buildPipes(mgr.cfg, targets); err != nil {
		return err
	}

	// Install signal handler for graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		sig := <-sigCh
		slog.Info("received signal, stopping dependencies", "signal", sig)
		mgr.Stop()
	}()

	for _, l := range layers {
		if err := mgr.startLayer(ctx, l); err != nil {
			mgr.pm.pipes.closeAll()
			return err
		}
	}

	// Spawn reaper to kill process groups if parent dies (macOS).
	// On Linux, Pdeathsig handles this at the kernel level.
	mgr.pm.mu.Lock()
	var pgids []int
	for _, p := range mgr.pm.procs {
		pgids = append(pgids, p.pgid)
	}
	mgr.pm.mu.Unlock()

	if len(pgids) > 0 {
		if err := spawnReaper(pgids); err != nil {
			slog.Warn("failed to spawn reaper", "error", err)
		}
	}

	return nil
}

// startLayer starts all deps in a layer concurrently and waits for readiness.
func (mgr *Manager) startLayer(ctx context.Context, l layer) error {
	var wg sync.WaitGroup
	errs := make(chan error, len(l))

	for _, name := range l {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			if err := mgr.startOne(ctx, name); err != nil {
				errs <- err
			}
		}(name)
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		return err
	}
	return nil
}

// startOne spawns a single dependency and waits for it to be ready.
func (mgr *Manager) startOne(ctx context.Context, name string) error {
	d := mgr.cfg.deps[name]

	if d.WaitFor.Timeout.Duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d.WaitFor.Timeout.Duration)
		defer cancel()
	}

	p, err := mgr.pm.spawn(ctx, name, d, mgr.baseDir)
	if err != nil {
		return err
	}

	return waitForReady(ctx, name, d.WaitFor, p)
}

// Stop kills all managed processes using their configured signal
// (default SIGTERM), waits briefly, then SIGKILL any survivors.
func (mgr *Manager) Stop() {
	slog.Info("stopping all dependencies")

	mgr.pm.mu.Lock()
	for name, p := range mgr.pm.procs {
		select {
		case <-p.done:
			continue
		default:
		}
		d := mgr.cfg.deps[name]
		sig := signalForName(d.Signal)
		slog.Info("sending signal", "name", name, "signal", sig)
		_ = syscall.Kill(-p.pgid, sig)
	}
	mgr.pm.mu.Unlock()

	timer := time.NewTimer(3 * time.Second)
	allDone := make(chan struct{})
	go func() {
		mgr.pm.waitAll()
		close(allDone)
	}()

	select {
	case <-allDone:
		timer.Stop()
	case <-timer.C:
		slog.Warn("graceful shutdown timed out, sending SIGKILL")
		mgr.pm.killAll(syscall.SIGKILL)
		mgr.pm.waitAll()
	}

	signal.Reset(syscall.SIGTERM, syscall.SIGINT)
}
