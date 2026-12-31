package tui

import (
	"errors"
	"strconv"

	"github.com/maoyeedy/unilaunch/internal/core"
)

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func errMessage(err error) string {
	if err == nil {
		return ""
	}
	var cliErr *core.CLIError
	if errors.As(err, &cliErr) && cliErr.Message != "" {
		return cliErr.Message
	}
	return err.Error()
}
