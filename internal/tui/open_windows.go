//go:build windows

package tui

import (
	"os/exec"
	"syscall"
)

// OpenPath opens a file, a link or a folder with the program that belongs to
// it.
func OpenPath(path string, isDir bool) error {
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", path)
	if isDir {
		cmd = exec.Command("explorer.exe", path)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	if !isDir {
		return cmd.Run()
	}
	// Explorer exits with 1 even when it opened the folder.
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
