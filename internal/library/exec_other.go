//go:build !windows

package library

import "os/exec"

func hideWindow(*exec.Cmd) {}

func lowPriority(*exec.Cmd) {}
