//go:build windows

package window

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32             = windows.NewLazySystemDLL("user32.dll")
	procGetWindow      = user32.NewProc("GetWindow")
	procGetWindowText  = user32.NewProc("GetWindowTextW")
	procIsIconic       = user32.NewProc("IsIconic")
	procShowWindow     = user32.NewProc("ShowWindow")
	procSetForeground  = user32.NewProc("SetForegroundWindow")
	procGetLastPopup   = user32.NewProc("GetLastActivePopup")
	procSendInput      = user32.NewProc("SendInput")
	enumCallback       = windows.NewCallback(enumWindow)
	errStayedInTheBack = errors.New("Windows kept its window in the background, use its taskbar button")
	errWindowNotFound  = errors.New("its window was not found")
)

const (
	gwOwner   = 4
	swRestore = 9
)

type search struct {
	pid   uint32
	best  windows.HWND
	named bool // best has an editor's title
}

func enumWindow(hwnd windows.HWND, s *search) uintptr {
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid != s.pid || !windows.IsWindowVisible(hwnd) {
		return 1
	}
	if owner, _, _ := procGetWindow.Call(uintptr(hwnd), gwOwner); owner != 0 {
		return 1
	}
	var buf [512]uint16
	n, _, _ := procGetWindowText.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	title := windows.UTF16ToString(buf[:n])
	if title == "" {
		return 1
	}
	named := strings.Contains(title, " - Unity ")
	if s.best == 0 || named && !s.named {
		s.best, s.named = hwnd, named
	}
	return 1
}

// Focus brings the main window of a process to the front.
func Focus(pid int) error {
	if pid <= 0 {
		return errWindowNotFound
	}
	s := search{pid: uint32(pid)}
	_ = windows.EnumWindows(enumCallback, unsafe.Pointer(&s))
	if s.best == 0 {
		return errWindowNotFound
	}
	if iconic, _, _ := procIsIconic.Call(uintptr(s.best)); iconic != 0 {
		procShowWindow.Call(uintptr(s.best), swRestore)
	}
	// A dialog the editor waits for is the window to answer first.
	target := s.best
	if popup, _, _ := procGetLastPopup.Call(uintptr(s.best)); popup != 0 && windows.IsWindowVisible(windows.HWND(popup)) {
		target = windows.HWND(popup)
	}
	if setForeground(target) {
		return nil
	}
	// Windows lets the process that made the last input take the front. A mouse
	// event that does nothing counts.
	var input [40]byte // INPUT, type 0 is the mouse
	procSendInput.Call(1, uintptr(unsafe.Pointer(&input[0])), inputSize)
	if setForeground(target) {
		return nil
	}
	return errStayedInTheBack
}

func setForeground(hwnd windows.HWND) bool {
	ok, _, _ := procSetForeground.Call(uintptr(hwnd))
	return ok != 0
}

// inputSize is sizeof(INPUT): a type, padding to pointer size, and MOUSEINPUT.
const inputSize = 8 + 3*unsafe.Sizeof(uintptr(0)) + 8
