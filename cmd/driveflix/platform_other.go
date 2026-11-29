//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func openBrowser(string) {}

func showMessage(title, text string, _ bool) { fmt.Fprintf(os.Stderr, "%s: %s\n", title, text) }

// detach lets a started program outlive this one.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
