//go:build !linux

package dependson

import "os/exec"

// setPdeathsig is a no-op on non-Linux platforms.
// macOS uses the reaper subprocess instead.
func setPdeathsig(_ *exec.Cmd) {}
