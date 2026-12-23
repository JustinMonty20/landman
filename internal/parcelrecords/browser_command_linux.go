package parcelrecords

import (
	"os"
	"os/exec"
	"syscall"
)

// ModifyCmdFunc replaces chromedp's Linux cleanup option; retain its behavior.
func setBrowserParentDeathSignal(cmd *exec.Cmd) {
	if _, lambda := os.LookupEnv("LAMBDA_TASK_ROOT"); lambda {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = new(syscall.SysProcAttr)
	}
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
}
