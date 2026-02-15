package dependson

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"maps"
	"sync"
	"syscall"
)

// proc tracks a running dependency process.
type proc struct {
	name string
	cmd  *exec.Cmd
	pgid int
	done chan struct{} // closed when cmd.Wait() returns
	err  error        // set before done is closed

	// stdout/stderr pipes for log pattern matching
	stdoutPipe io.ReadCloser
	stderrPipe io.ReadCloser

	// combined stdout+stderr for log pattern scanning
	logReader io.Reader

	// cleanupFiles are files opened for this proc that should be closed after exit.
	cleanupFiles []*os.File
}

// procManager tracks all running dependency processes.
type procManager struct {
	mu    sync.Mutex
	procs map[string]*proc
	pipes *pipeRegistry
}

func newProcManager() *procManager {
	return &procManager{
		procs: make(map[string]*proc),
		pipes: newPipeRegistry(),
	}
}

// spawn starts a process for the given dependency.
// It sets up process group isolation and output handling.
func (pm *procManager) spawn(ctx context.Context, name string, dep dep, baseDir string) (*proc, error) {
	if len(dep.Cmd) == 0 {
		return nil, fmt.Errorf("dependency %q: empty cmd", name)
	}

	cmd := exec.CommandContext(ctx, dep.Cmd[0], dep.Cmd[1:]...)

	// Process group isolation: child gets its own pgid
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	setPdeathsig(cmd)

	// Working directory
	if dep.Cwd != "" {
		if filepath.IsAbs(dep.Cwd) {
			cmd.Dir = dep.Cwd
		} else {
			cmd.Dir = filepath.Join(baseDir, dep.Cwd)
		}
	} else {
		cmd.Dir = baseDir
	}

	p := &proc{
		name: name,
		cmd:  cmd,
		done: make(chan struct{}),
	}

	// Apply FD specs if present.
	if err := pm.applyFDSpecs(cmd, p, name, dep, baseDir); err != nil {
		return nil, err
	}

	// If log pattern matching is needed, pipe whichever streams aren't
	// already assigned (by FD specs) and merge them concurrently.
	// io.MultiReader is wrong here: it reads the first reader to EOF
	// before starting the second, so stderr patterns are invisible
	// until stdout closes.
	if dep.WaitFor.LogPattern != "" && p.logReader == nil {
		pr, pw := io.Pipe()
		var wg sync.WaitGroup

		if cmd.Stdout == nil {
			stdoutPipe, err := cmd.StdoutPipe()
			if err != nil {
				return nil, fmt.Errorf("dependency %q: stdout pipe: %w", name, err)
			}
			p.stdoutPipe = stdoutPipe
			wg.Add(1)
			go func() { defer wg.Done(); _, _ = io.Copy(pw, stdoutPipe) }()
		}
		if cmd.Stderr == nil {
			stderrPipe, err := cmd.StderrPipe()
			if err != nil {
				return nil, fmt.Errorf("dependency %q: stderr pipe: %w", name, err)
			}
			p.stderrPipe = stderrPipe
			wg.Add(1)
			go func() { defer wg.Done(); _, _ = io.Copy(pw, stderrPipe) }()
		}

		go func() { wg.Wait(); _ = pw.Close() }()
		p.logReader = pr
	}

	// Defaults: inherit parent if nothing else set.
	if cmd.Stdout == nil {
		cmd.Stdout = os.Stdout
	}
	if cmd.Stderr == nil {
		cmd.Stderr = os.Stderr
	}

	slog.Info("starting dependency", "name", name, "cmd", strings.Join(dep.Cmd, " "))

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("dependency %q: start: %w", name, err)
	}

	p.pgid = cmd.Process.Pid // Setpgid makes pgid == pid

	// Reap goroutine: prevents zombies, captures exit status
	go func() {
		p.err = cmd.Wait()
		for _, f := range p.cleanupFiles {
			_ = f.Close()
		}
		close(p.done)
		if p.err != nil {
			slog.Info("dependency exited", "name", name, "error", p.err)
		} else {
			slog.Info("dependency exited", "name", name, "status", 0)
		}
	}()

	pm.mu.Lock()
	pm.procs[name] = p
	pm.mu.Unlock()

	return p, nil
}

// applyFDSpecs wires up file descriptors based on the dep's FDs map and
// legacy stdout/stderr fields. Handles file, pipe, null, and inherit specs.
func (pm *procManager) applyFDSpecs(cmd *exec.Cmd, p *proc, name string, dep dep, baseDir string) error {
	devNull := func() (*os.File, error) { return os.OpenFile(os.DevNull, os.O_RDWR, 0) }

	// Legacy stdout/stderr fields (lower priority than FDs map).
	if dep.Stdout != "" {
		if _, hasFD := dep.FDs["stdout"]; !hasFD {
			f, err := createOutputFile(baseDir, dep.Stdout)
			if err != nil {
				return fmt.Errorf("dependency %q: stdout file: %w", name, err)
			}
			cmd.Stdout = f
			p.cleanupFiles = append(p.cleanupFiles, f)
		}
	}
	if dep.Stderr != "" {
		if _, hasFD := dep.FDs["stderr"]; !hasFD {
			f, err := createOutputFile(baseDir, dep.Stderr)
			if err != nil {
				return fmt.Errorf("dependency %q: stderr file: %w", name, err)
			}
			cmd.Stderr = f
			p.cleanupFiles = append(p.cleanupFiles, f)
		}
	}

	// Check if any pipe consumer references this target's streams.
	// If so, wire the write-end as this target's output.
	for _, stream := range []string{"stdout", "stderr"} {
		if wf := pm.pipes.sourceFile(name, stream); wf != nil {
			switch stream {
			case "stdout":
				if cmd.Stdout == nil {
					cmd.Stdout = wf
					p.cleanupFiles = append(p.cleanupFiles, wf)
				}
			case "stderr":
				if cmd.Stderr == nil {
					cmd.Stderr = wf
					p.cleanupFiles = append(p.cleanupFiles, wf)
				}
			}
		}
	}

	// For extra FDs (fd >= 3), check if any consumer references them.
	for i := 3; i < 20; i++ {
		stream := fmt.Sprintf("fd%d", i)
		if wf := pm.pipes.sourceFile(name, stream); wf != nil {
			ensureExtraFiles(cmd, i)
			cmd.ExtraFiles[i-3] = wf
			p.cleanupFiles = append(p.cleanupFiles, wf)
		}
	}

	// Now apply explicit FDs map entries (highest priority).
	for fdKey, spec := range dep.FDs {
		fdNum, err := parseFDNumber(fdKey)
		if err != nil {
			return fmt.Errorf("dependency %q: %w", name, err)
		}

		ft, err := parseFDSpec(spec)
		if err != nil {
			return fmt.Errorf("dependency %q fd %q: %w", name, fdKey, err)
		}

		var f *os.File
		switch ft.kind {
		case "null":
			f, err = devNull()
			if err != nil {
				return fmt.Errorf("dependency %q fd %q: opening /dev/null: %w", name, fdKey, err)
			}
			p.cleanupFiles = append(p.cleanupFiles, f)

		case "inherit":
			// For stdin/stdout/stderr, inherit means use parent's fd.
			// For extra fds, inherit doesn't make sense — skip.
			switch fdNum {
			case 0:
				cmd.Stdin = os.Stdin
			case 1:
				cmd.Stdout = os.Stdout
			case 2:
				cmd.Stderr = os.Stderr
			}
			continue

		case "file":
			forWrite := fdNum != 0 // stdin reads, everything else writes
			f, err = openFDFile(baseDir, ft.path, forWrite)
			if err != nil {
				return fmt.Errorf("dependency %q fd %q: %w", name, fdKey, err)
			}
			p.cleanupFiles = append(p.cleanupFiles, f)

		case "pipe":
			// Look up the read end from the pipe registry.
			f = pm.pipes.sinkFile(name, fdKey)
			if f == nil {
				return fmt.Errorf("dependency %q fd %q: pipe %s.%s not found in registry",
					name, fdKey, ft.target, ft.stream)
			}
			p.cleanupFiles = append(p.cleanupFiles, f)
		}

		switch fdNum {
		case 0:
			cmd.Stdin = f
		case 1:
			cmd.Stdout = f
		case 2:
			cmd.Stderr = f
		default:
			ensureExtraFiles(cmd, fdNum)
			cmd.ExtraFiles[fdNum-3] = f
		}
	}

	return nil
}

// ensureExtraFiles grows cmd.ExtraFiles so that index fdNum-3 is valid.
func ensureExtraFiles(cmd *exec.Cmd, fdNum int) {
	idx := fdNum - 3
	for len(cmd.ExtraFiles) <= idx {
		cmd.ExtraFiles = append(cmd.ExtraFiles, nil)
	}
}

// killAll sends the specified signal to all process groups.
func (pm *procManager) killAll(sig syscall.Signal) {
	pm.mu.Lock()
	procs := make(map[string]*proc, len(pm.procs))
	maps.Copy(procs, pm.procs)
	pm.mu.Unlock()

	for name, p := range procs {
		select {
		case <-p.done:
			continue // already dead
		default:
		}
		slog.Info("killing dependency", "name", name, "signal", sig, "pgid", p.pgid)
		// Negative pgid kills the entire process group
		if err := syscall.Kill(-p.pgid, sig); err != nil {
			slog.Warn("kill failed", "name", name, "error", err)
		}
	}
}

// waitAll waits for all processes to exit.
func (pm *procManager) waitAll() {
	pm.mu.Lock()
	procs := make(map[string]*proc, len(pm.procs))
	maps.Copy(procs, pm.procs)
	pm.mu.Unlock()

	for _, p := range procs {
		<-p.done
	}
}

// signalForName returns the syscall signal for a string like "SIGTERM".
func signalForName(name string) syscall.Signal {
	switch strings.ToUpper(name) {
	case "SIGTERM", "":
		return syscall.SIGTERM
	case "SIGKILL":
		return syscall.SIGKILL
	case "SIGINT":
		return syscall.SIGINT
	case "SIGQUIT":
		return syscall.SIGQUIT
	case "SIGHUP":
		return syscall.SIGHUP
	default:
		return syscall.SIGTERM
	}
}

func createOutputFile(baseDir, path string) (*os.File, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	return os.Create(path)
}
