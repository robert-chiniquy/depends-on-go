package dependson

import (
	"context"
	"syscall"
	"testing"
	"time"
)

func TestSpawnAndReap(t *testing.T) {
	pm := newProcManager()
	d := dep{Cmd: []string{"echo", "hello"}}

	p, err := pm.spawn(context.Background(), "echo", d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
		t.Fatal("process didn't exit in time")
	}

	if p.err != nil {
		t.Errorf("expected clean exit, got: %v", p.err)
	}
}

func TestSpawnSetsProcessGroup(t *testing.T) {
	pm := newProcManager()
	d := dep{Cmd: []string{"sleep", "60"}}

	p, err := pm.spawn(context.Background(), "sleeper", d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Kill(-p.pgid, syscall.SIGKILL) }()

	if p.pgid == 0 {
		t.Fatal("pgid should be nonzero")
	}

	if p.pgid != p.cmd.Process.Pid {
		t.Errorf("pgid %d != pid %d", p.pgid, p.cmd.Process.Pid)
	}
}

func TestKillAllStopsProcesses(t *testing.T) {
	pm := newProcManager()
	d := dep{Cmd: []string{"sleep", "60"}}

	p, err := pm.spawn(context.Background(), "sleeper", d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	pm.killAll(syscall.SIGKILL)

	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
		t.Fatal("process didn't die after SIGKILL")
	}
}

func TestWaitAllBlocksUntilDone(t *testing.T) {
	pm := newProcManager()
	d := dep{Cmd: []string{"echo", "fast"}}

	_, err := pm.spawn(context.Background(), "fast", d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		pm.waitAll()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("waitAll didn't return")
	}
}
