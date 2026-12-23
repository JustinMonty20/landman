//go:build !linux

package parcelrecords

import "os/exec"

func setBrowserParentDeathSignal(*exec.Cmd) {}
