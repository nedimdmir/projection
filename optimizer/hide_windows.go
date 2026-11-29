//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideWindow prevents a console window from flashing for every adb call.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
