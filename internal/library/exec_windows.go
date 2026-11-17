//go:build windows

package library

import (
	"os/exec"
	"syscall"
)

// lowPriority runs long encodes below normal priority so the PC stays
// responsive and playback is never starved.
func lowPriority(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000 | 0x00004000} // + BELOW_NORMAL_PRIORITY_CLASS
}

// hideWindow stops ffprobe from flashing a console window on Windows.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
