//go:build !windows

package core

import "os/exec"

func applySysProcAttr(_ *exec.Cmd) {}
