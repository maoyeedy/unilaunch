//go:build !windows

package tui

import (
	"os/exec"
	"runtime"
)

// OpenPath opens a file, a link or a folder with the program that belongs to
// it.
func OpenPath(path string, isDir bool) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", path)
	} else {
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Run()
}
