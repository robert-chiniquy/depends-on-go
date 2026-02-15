package dependson

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
)

// spawnReaper starts a shell subprocess that monitors the parent process.
// If the parent dies (even via SIGKILL), the reaper detects it via ppid change
// and kills the listed process groups.
//
// On Linux, Pdeathsig handles this at the kernel level. The reaper is the
// macOS equivalent — a userspace watchdog.
//
// Uses a shell one-liner rather than re-execing the binary, because this is
// a library with no main() to wire into.
func spawnReaper(pgids []int) error {
	if runtime.GOOS == "linux" {
		return nil
	}

	if len(pgids) == 0 {
		return nil
	}

	parentPid := os.Getpid()

	// Build kill commands for each pgid
	var kills []string
	for _, pgid := range pgids {
		kills = append(kills, fmt.Sprintf("kill -9 -%d 2>/dev/null", pgid))
	}
	killAll := strings.Join(kills, "; ")

	// Shell one-liner: poll ppid every 500ms, kill groups when parent dies.
	// When the parent pid changes (typically to 1/launchd), the parent is gone.
	script := fmt.Sprintf(
		`while [ "$(ps -o ppid= -p $$)" != "" ] && kill -0 %d 2>/dev/null; do sleep 0.5; done; %s`,
		parentPid, killAll,
	)

	cmd := exec.Command("sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("reaper: start: %w", err)
	}

	// Don't wait — let it outlive us if needed. That's the whole point.
	go func() { _ = cmd.Wait() }()

	slog.Info("reaper spawned", "pid", cmd.Process.Pid, "watching_pid", parentPid)
	return nil
}

