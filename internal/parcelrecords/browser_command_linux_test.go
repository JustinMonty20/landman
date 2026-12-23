package parcelrecords

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

func TestSetBrowserParentDeathSignal(t *testing.T) {
	t.Run("sets SIGKILL by default", func(t *testing.T) {
		t.Setenv("LAMBDA_TASK_ROOT", "")
		if err := os.Unsetenv("LAMBDA_TASK_ROOT"); err != nil {
			t.Fatal(err)
		}
		cmd := &exec.Cmd{}
		setBrowserParentDeathSignal(cmd)
		if cmd.SysProcAttr == nil {
			t.Fatal("SysProcAttr was not initialized")
		}
		if cmd.SysProcAttr.Pdeathsig != syscall.SIGKILL {
			t.Fatalf("Pdeathsig = %v, want %v", cmd.SysProcAttr.Pdeathsig, syscall.SIGKILL)
		}
	})

	t.Run("preserves existing SysProcAttr fields", func(t *testing.T) {
		t.Setenv("LAMBDA_TASK_ROOT", "")
		if err := os.Unsetenv("LAMBDA_TASK_ROOT"); err != nil {
			t.Fatal(err)
		}
		existing := &syscall.SysProcAttr{Setpgid: true}
		cmd := &exec.Cmd{SysProcAttr: existing}
		setBrowserParentDeathSignal(cmd)
		if cmd.SysProcAttr != existing {
			t.Fatal("SysProcAttr pointer was replaced")
		}
		if !cmd.SysProcAttr.Setpgid {
			t.Fatal("existing Setpgid field was cleared")
		}
		if cmd.SysProcAttr.Pdeathsig != syscall.SIGKILL {
			t.Fatalf("Pdeathsig = %v, want %v", cmd.SysProcAttr.Pdeathsig, syscall.SIGKILL)
		}
	})

	t.Run("skipped when LAMBDA_TASK_ROOT is set", func(t *testing.T) {
		t.Setenv("LAMBDA_TASK_ROOT", "/var/task")
		cmd := &exec.Cmd{}
		setBrowserParentDeathSignal(cmd)
		if cmd.SysProcAttr != nil {
			t.Fatalf("SysProcAttr = %+v, want nil", cmd.SysProcAttr)
		}

		existing := &syscall.SysProcAttr{Setpgid: true}
		cmdWithAttr := &exec.Cmd{SysProcAttr: existing}
		setBrowserParentDeathSignal(cmdWithAttr)
		if cmdWithAttr.SysProcAttr.Pdeathsig != 0 {
			t.Fatalf("Pdeathsig = %v, want 0", cmdWithAttr.SysProcAttr.Pdeathsig)
		}
		if !cmdWithAttr.SysProcAttr.Setpgid {
			t.Fatal("existing Setpgid field was cleared")
		}
	})

	t.Run("skipped when LAMBDA_TASK_ROOT is empty", func(t *testing.T) {
		t.Setenv("LAMBDA_TASK_ROOT", "")
		cmd := &exec.Cmd{}
		setBrowserParentDeathSignal(cmd)
		if cmd.SysProcAttr != nil {
			t.Fatalf("SysProcAttr = %+v, want nil", cmd.SysProcAttr)
		}
	})
}
