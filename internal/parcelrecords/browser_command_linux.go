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
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
