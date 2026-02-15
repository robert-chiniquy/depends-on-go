package dependson

import (
	"context"
	"net"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestWaitForPortConnects(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	port := ln.Addr().(*net.TCPAddr).Port

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := waitForPort(ctx, "test", port); err != nil {
		t.Fatal(err)
	}
}

func TestWaitForPortTimesOut(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	err := waitForPort(ctx, "test", 19999)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestWaitForExitSuccess(t *testing.T) {
	pm := newProcManager()
	d := dep{Cmd: []string{"true"}}

	p, err := pm.spawn(context.Background(), "true", d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	zero := 0
	if err := waitForExit(ctx, "true", zero, p); err != nil {
		t.Fatal(err)
	}
}

func TestWaitForExitFailure(t *testing.T) {
	pm := newProcManager()
	d := dep{Cmd: []string{"false"}}

	p, err := pm.spawn(context.Background(), "false", d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	zero := 0
	err = waitForExit(ctx, "false", zero, p)
	if err == nil {
		t.Fatal("expected error for non-zero exit")
	}
}

func TestWaitForNoStrategy(t *testing.T) {
	ctx := context.Background()
	p := &proc{done: make(chan struct{})}
	if err := waitForReady(ctx, "test", waitFor{}, p); err != nil {
		t.Fatal(err)
	}
}

func TestWaitForLogStderr(t *testing.T) {
	// Pattern written to stderr should be detected even when
	// stdout is wired elsewhere (e.g., to a file).
	pm := newProcManager()
	d := dep{
		Cmd: []string{"sh", "-c", "echo ready >&2; sleep 60"},
		WaitFor: waitFor{LogPattern: "ready"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	p, err := pm.spawn(ctx, "stderr-log", d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { pm.killAll(syscall.SIGKILL); pm.waitAll() }()

	if err := waitForLog(ctx, "stderr-log", "ready", p); err != nil {
		t.Fatalf("expected log pattern match on stderr, got: %v", err)
	}
}

func TestWaitForLogStdoutFilePlusStderr(t *testing.T) {
	// When stdout is wired to a file via FD spec, log_pattern
	// should still work by scanning stderr alone.
	pm := newProcManager()
	outFile := filepath.Join(t.TempDir(), "out.txt")
	d := dep{
		Cmd:     []string{"sh", "-c", "echo stdout-data; echo listening >&2; sleep 60"},
		WaitFor: waitFor{LogPattern: "listening"},
		FDs:     map[string]fdSpec{"stdout": fdSpec("file:" + outFile)},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	p, err := pm.spawn(ctx, "mixed", d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { pm.killAll(syscall.SIGKILL); pm.waitAll() }()

	if err := waitForLog(ctx, "mixed", "listening", p); err != nil {
		t.Fatalf("expected log pattern match on stderr when stdout is filed, got: %v", err)
	}
}
