package core

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}

func TestFindExecutableWindows(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "unity"))
	writeTestFile(t, filepath.Join(dir, "unity.cmd"))
	writeTestFile(t, filepath.Join(dir, "unity.exe"))
	if got, want := FindExecutable(dir, "windows"), filepath.Join(dir, "unity.exe"); got != want {
		t.Fatalf("FindExecutable = %q, want %q", got, want)
	}

	dirCmd := t.TempDir()
	writeTestFile(t, filepath.Join(dirCmd, "unity"))
	writeTestFile(t, filepath.Join(dirCmd, "unity.cmd"))
	if got, want := FindExecutable(dirCmd, "windows"), filepath.Join(dirCmd, "unity.cmd"); got != want {
		t.Fatalf("FindExecutable cmd = %q, want %q", got, want)
	}

	dirPlain := t.TempDir()
	writeTestFile(t, filepath.Join(dirPlain, "unity"))
	if got, want := FindExecutable(dirPlain, "windows"), filepath.Join(dirPlain, "unity"); got != want {
		t.Fatalf("FindExecutable plain = %q, want %q", got, want)
	}

	dirDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dirDir, "unity.exe"), 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	writeTestFile(t, filepath.Join(dirDir, "unity"))
	if got, want := FindExecutable(dirDir, "windows"), filepath.Join(dirDir, "unity"); got != want {
		t.Fatalf("FindExecutable skip dir = %q, want %q", got, want)
	}
}

func TestFindExecutableLinux(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "unity"))
	if got, want := FindExecutable(dir, "linux"), filepath.Join(dir, "unity"); got != want {
		t.Fatalf("FindExecutable = %q, want %q", got, want)
	}

	dirWin := t.TempDir()
	writeTestFile(t, filepath.Join(dirWin, "unity.exe"))
	if got := FindExecutable(dirWin, "linux"); got != "" {
		t.Fatalf("FindExecutable linux found Windows exe: %q", got)
	}
}

func TestFindExecutablePathParsing(t *testing.T) {
	t.Parallel()
	dirA := t.TempDir()
	dirB := t.TempDir()
	writeTestFile(t, filepath.Join(dirA, "unity"))
	writeTestFile(t, filepath.Join(dirB, "unity.exe"))

	pathEnv := "  ; \"" + dirA + "\" ;" + dirB
	if got, want := FindExecutable(pathEnv, "windows"), filepath.Join(dirA, "unity"); got != want {
		t.Fatalf("FindExecutable quoted = %q, want %q", got, want)
	}

	dirEmpty := t.TempDir()
	writeTestFile(t, filepath.Join(dirB, "unity"))
	linuxPath := dirEmpty + ":" + dirB
	if got, want := FindExecutable(linuxPath, "linux"), filepath.Join(dirB, "unity"); got != want {
		t.Fatalf("FindExecutable linux path = %q, want %q", got, want)
	}

	if got := FindExecutable("", "windows"); got != "" {
		t.Fatalf("FindExecutable empty path = %q", got)
	}
	if got := FindExecutable("   ", "linux"); got != "" {
		t.Fatalf("FindExecutable blank path = %q", got)
	}
	if got := FindExecutable(t.TempDir(), "linux"); got != "" {
		t.Fatalf("FindExecutable missing = %q", got)
	}
	if got := FindExecutable(filepath.Join(dirA, "missing"), "linux"); got != "" {
		t.Fatalf("FindExecutable missing dir = %q", got)
	}
}

func TestLookPathMatchesFindExecutable(t *testing.T) {
	t.Parallel()
	want := FindExecutable(os.Getenv("PATH"), runtime.GOOS)
	if got := LookPath(); got != want {
		t.Fatalf("LookPath() = %q, want %q", got, want)
	}
}
