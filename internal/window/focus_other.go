//go:build !windows

package window

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
)

// Focus brings the main window of a process to the front.
func Focus(pid int) error {
	if runtime.GOOS != "darwin" {
		return errors.New("not supported on this system")
	}
	if pid <= 0 {
		return errors.New("its window was not found")
	}
	script := fmt.Sprintf(`tell application "System Events" to set frontmost of (first process whose unix id is %d) to true`, pid)
	if err := exec.Command("osascript", "-e", script).Run(); err != nil {
		return errors.New("allow your terminal to control System Events in Privacy & Security > Automation")
	}
	return nil
}
