package dependson

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net"
	"os/exec"
	"regexp"
	"time"
)

// waitForReady blocks until the dependency is ready or the context is cancelled.
func waitForReady(ctx context.Context, name string, wf waitFor, p *proc) error {
	if wf.Port > 0 {
		return waitForPort(ctx, name, wf.Port)
	}
	if wf.ExitCode != nil {
		return waitForExit(ctx, name, *wf.ExitCode, p)
	}
	if wf.LogPattern != "" {
		return waitForLog(ctx, name, wf.LogPattern, p)
	}
	// No wait strategy: ready immediately after start
	slog.Info("dependency ready (no wait strategy)", "name", name)
	return nil
}

// waitForPort dials a TCP port with exponential backoff.
func waitForPort(ctx context.Context, name string, port int) error {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	backoff := 50 * time.Millisecond
	maxBackoff := 500 * time.Millisecond

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("dependency %q: timed out waiting for port %d: %w", name, port, ctx.Err())
		default:
		}

		conn, err := net.DialTimeout("tcp", addr, backoff)
		if err == nil {
			_ = conn.Close()
			slog.Info("dependency ready", "name", name, "port", port)
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("dependency %q: timed out waiting for port %d: %w", name, port, ctx.Err())
		case <-time.After(backoff):
		}

		backoff = min(backoff*2, maxBackoff)
	}
}

// waitForExit waits for the process to exit with the expected code.
func waitForExit(ctx context.Context, name string, code int, p *proc) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("dependency %q: timed out waiting for exit: %w", name, ctx.Err())
	case <-p.done:
		if code == 0 && p.err == nil {
			slog.Info("dependency ready", "name", name, "exit_code", 0)
			return nil
		}
		if p.err != nil && code != 0 {
			// Check if the exit code matches
			if exitErr, ok := p.err.(*exec.ExitError); ok {
				if exitErr.ExitCode() == code {
					slog.Info("dependency ready", "name", name, "exit_code", code)
					return nil
				}
			}
		}
		if code == 0 && p.err != nil {
			return fmt.Errorf("dependency %q: exited with error: %w", name, p.err)
		}
		return fmt.Errorf("dependency %q: exited with unexpected code (wanted %d)", name, code)
	}
}

// waitForLog scans the process output for a regex pattern match.
func waitForLog(ctx context.Context, name string, pattern string, p *proc) error {
	if p.logReader == nil {
		return fmt.Errorf("dependency %q: log_pattern requires stdout/stderr pipes", name)
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Errorf("dependency %q: invalid log_pattern %q: %w", name, pattern, err)
	}

	matched := make(chan struct{})
	errCh := make(chan error, 1)

	go func() {
		scanner := bufio.NewScanner(p.logReader)
		for scanner.Scan() {
			line := scanner.Text()
			if re.MatchString(line) {
				close(matched)
				return
			}
		}
		if err := scanner.Err(); err != nil {
			errCh <- fmt.Errorf("dependency %q: log scan error: %w", name, err)
		} else {
			errCh <- fmt.Errorf("dependency %q: process output closed without matching %q", name, pattern)
		}
	}()

	select {
	case <-ctx.Done():
		return fmt.Errorf("dependency %q: timed out waiting for log pattern %q: %w", name, pattern, ctx.Err())
	case <-matched:
		slog.Info("dependency ready", "name", name, "log_pattern", pattern)
		return nil
	case err := <-errCh:
		return err
	}
}
