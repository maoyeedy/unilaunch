package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestExecRunnerHelper(t *testing.T) {
	mode := os.Getenv("UNILAUNCH_EXEC_HELPER")
	if mode == "" {
		return
	}
	switch mode {
	case "exit":
		fmt.Fprint(os.Stdout, "out\n")
		fmt.Fprint(os.Stderr, "err\n")
		os.Exit(7)
	case "env":
		fmt.Fprintf(os.Stdout, "UNITY_NO_UPDATE_CHECK=%s\nUNITY_NO_CRASH_REPORT=%s\nKEEP=%s\n",
			os.Getenv("UNITY_NO_UPDATE_CHECK"),
			os.Getenv("UNITY_NO_CRASH_REPORT"),
			os.Getenv("UNILAUNCH_KEEP_ME"))
		os.Exit(0)
	case "leave-child":
		child := exec.Command(os.Args[0], os.Args[1:]...)
		child.Env = append(os.Environ(), "UNILAUNCH_EXEC_HELPER=sleep")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		fmt.Print(child.Process.Pid)
		os.Exit(0)
	case "sleep":
		time.Sleep(5 * time.Second)
		os.Exit(0)
	}
	os.Exit(0)
}

func helperExe(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	return exe
}

func TestExecRunnerCapturesOutputAndExitCode(t *testing.T) {
	t.Setenv("UNILAUNCH_EXEC_HELPER", "exit")
	stdout, stderr, code, err := (ExecRunner{}).Run(context.Background(), helperExe(t), []string{"-test.run=^TestExecRunnerHelper$"})
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}
	if code != 7 {
		t.Fatalf("exitCode = %d, want 7", code)
	}
	if string(stdout) != "out\n" {
		t.Fatalf("stdout = %q, want out\\n", stdout)
	}
	if string(stderr) != "err\n" {
		t.Fatalf("stderr = %q, want err\\n", stderr)
	}
}

func TestExecRunnerInheritsAndAppendsEnv(t *testing.T) {
	t.Setenv("UNILAUNCH_EXEC_HELPER", "env")
	t.Setenv("UNILAUNCH_KEEP_ME", "yes")
	t.Setenv("UNITY_NO_UPDATE_CHECK", "0")
	t.Setenv("UNITY_NO_CRASH_REPORT", "0")
	stdout, stderr, code, err := (ExecRunner{}).Run(context.Background(), helperExe(t), []string{"-test.run=^TestExecRunnerHelper$"})
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}
	if code != 0 {
		t.Fatalf("exitCode = %d, want 0", code)
	}
	if len(stderr) != 0 {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	want := "UNITY_NO_UPDATE_CHECK=1\nUNITY_NO_CRASH_REPORT=1\nKEEP=yes\n"
	if string(stdout) != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestExecRunnerSpawnError(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "does-not-exist-unilaunch")
	stdout, stderr, code, err := (ExecRunner{}).Run(context.Background(), missing, []string{"projects", "--all"})
	if err == nil {
		t.Fatal("Run error = nil, want spawn error")
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		t.Fatalf("spawn error should not be *exec.ExitError: %v", err)
	}
	if len(stdout) != 0 || len(stderr) != 0 {
		t.Fatalf("stdout=%q stderr=%q, want empty", stdout, stderr)
	}
	if code != -1 {
		t.Fatalf("exitCode = %d, want -1", code)
	}
}

func TestExecRunnerContextFailures(t *testing.T) {
	t.Setenv("UNILAUNCH_EXEC_HELPER", "sleep")

	t.Run("timeout", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		_, _, _, err := (ExecRunner{}).Run(ctx, helperExe(t), []string{"-test.run=^TestExecRunnerHelper$"})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want DeadlineExceeded", err)
		}
	})

	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(150 * time.Millisecond)
			cancel()
		}()
		defer cancel()
		_, _, _, err := (ExecRunner{}).Run(ctx, helperExe(t), []string{"-test.run=^TestExecRunnerHelper$"})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want Canceled", err)
		}
	})
}

// An editor that keeps the CLI's output open does not make the launch a failure.
func TestExecRunnerSuccessWithAChildThatHoldsTheOutput(t *testing.T) {
	t.Setenv("UNILAUNCH_EXEC_HELPER", "leave-child")
	stdout, stderr, code, err := (ExecRunner{}).Run(context.Background(), helperExe(t), []string{"-test.run=^TestExecRunnerHelper$"})
	// Windows cannot delete the test binary while the child runs it.
	if pid, convErr := strconv.Atoi(string(stdout)); convErr != nil {
		t.Errorf("child pid: %v", convErr)
	} else if child, findErr := os.FindProcess(pid); findErr == nil {
		_ = child.Kill()
		_, _ = child.Wait()
	}
	if err != nil || code != 0 {
		t.Fatalf("exit %d, error %v, stderr %q", code, err, stderr)
	}
}
