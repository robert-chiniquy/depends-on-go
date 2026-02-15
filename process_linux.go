package dependson

import (
	"os/exec"
	"syscall"
)

// setPdeathsig sets Pdeathsig on Linux so children get SIGKILL when parent dies.
func setPdeathsig(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
}
