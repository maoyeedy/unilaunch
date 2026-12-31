package core

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Runner executes the unity CLI and returns its captured output and exit code.
type Runner interface {
	Run(ctx context.Context, exe string, args []string) (stdout, stderr []byte, exitCode int, err error)
}

// ExecRunner runs the real unity executable as a subprocess.
type ExecRunner struct{}

var bufferPool = sync.Pool{
	New: func() any { return new(bytes.Buffer) },
}

func acquireBuffer() *bytes.Buffer {
	b := bufferPool.Get().(*bytes.Buffer)
	b.Reset()
	return b
}

func releaseBuffer(b *bytes.Buffer) {
	b.Reset()
	if b.Cap() <= 1<<20 {
		bufferPool.Put(b)
	}
}

func cloneBytes(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	out := make([]byte, len(b))
	copy(out, b)
	return out
}

// Run executes exe with args and captures stdout and stderr separately.
func (ExecRunner) Run(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Stdin = nil
	outBuf := acquireBuffer()
	errBuf := acquireBuffer()
	defer releaseBuffer(outBuf)
	defer releaseBuffer(errBuf)
	cmd.Stdout = outBuf
	cmd.Stderr = errBuf
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(os.Environ(), "UNITY_NO_UPDATE_CHECK=1", "UNITY_NO_CRASH_REPORT=1")
	applySysProcAttr(cmd)

	runErr := cmd.Run()
	stdout := cloneBytes(outBuf.Bytes())
	stderr := cloneBytes(errBuf.Bytes())
	if runErr == nil {
		return stdout, stderr, 0, nil
	}
	if errors.Is(runErr, exec.ErrWaitDelay) && cmd.ProcessState.Success() {
		return stdout, stderr, 0, nil // it did its work; a program it started still holds the output
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			return stdout, stderr, exitErr.ExitCode(), ctxErr
		}
		return stdout, stderr, -1, ctxErr
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		return stdout, stderr, exitErr.ExitCode(), nil
	}
	return stdout, stderr, -1, runErr
}
