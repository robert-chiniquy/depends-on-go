package dependson

import (
	"context"
	"net"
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
