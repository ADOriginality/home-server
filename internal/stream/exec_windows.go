//go:build windows

package stream

import (
	"os/exec"
	"syscall"
)

// HideWindow stops ffmpeg from flashing a console window on Windows.
func HideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
