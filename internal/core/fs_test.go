package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeUnityProject(t *testing.T, dir string) {
	t.Helper()
	settings := filepath.Join(dir, "ProjectSettings")
	if err := os.MkdirAll(settings, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(settings, "ProjectVersion.txt"), []byte("m_EditorVersion: 6000.3.27f1\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestProjectVersion(t *testing.T) {
	t.Parallel()
	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		settings := filepath.Join(dir, "ProjectSettings")
		if err := os.MkdirAll(settings, 0o755); err != nil {
			t.Fatal(err)
		}
		content := "m_EditorVersion: 6000.3.27f1\r\nm_EditorVersionWithRevision: 6000.3.27f1 (abc)\r\n"
		if err := os.WriteFile(filepath.Join(settings, "ProjectVersion.txt"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		version, ok := ProjectVersion(dir)
		if !ok || version != "6000.3.27f1" {
			t.Fatalf("ProjectVersion = %q, %v", version, ok)
		}
	})

	t.Run("no version line", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		settings := filepath.Join(dir, "ProjectSettings")
		if err := os.MkdirAll(settings, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(settings, "ProjectVersion.txt"), []byte("something else\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		version, ok := ProjectVersion(dir)
		if !ok || version != "" {
			t.Fatalf("ProjectVersion = %q, %v; want empty, true", version, ok)
		}
	})

	t.Run("sanitized", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		settings := filepath.Join(dir, "ProjectSettings")
		if err := os.MkdirAll(settings, 0o755); err != nil {
			t.Fatal(err)
		}
		content := "m_EditorVersion: 6000.3.27f1\x1b[31m\x07 \n"
		if err := os.WriteFile(filepath.Join(settings, "ProjectVersion.txt"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		version, ok := ProjectVersion(dir)
		if !ok || version != "6000.3.27f1" {
			t.Fatalf("ProjectVersion sanitized = %q, %v", version, ok)
		}
	})

	t.Run("missing", func(t *testing.T) {
		t.Parallel()
		if version, ok := ProjectVersion(t.TempDir()); ok || version != "" {
			t.Fatalf("ProjectVersion missing = %q, %v", version, ok)
		}
		if version, ok := ProjectVersion(filepath.Join(t.TempDir(), "nope")); ok || version != "" {
			t.Fatalf("ProjectVersion missing dir = %q, %v", version, ok)
		}
	})
}

func TestIsUnityProject(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if IsUnityProject(dir) {
		t.Fatal("empty dir reported as Unity project")
	}
	writeUnityProject(t, dir)
	if !IsUnityProject(dir) {
		t.Fatal("Unity project not detected")
	}
	fileDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(fileDir, "ProjectSettings", "ProjectVersion.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	if IsUnityProject(fileDir) {
		t.Fatal("ProjectVersion.txt directory reported as Unity project")
	}
	if IsUnityProject(filepath.Join(t.TempDir(), "missing")) {
		t.Fatal("missing dir reported as Unity project")
	}
}

func TestFindSolutionFile(t *testing.T) {
	t.Parallel()
	write := func(t *testing.T, path string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("slnx preferred sorted ci", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		write(t, filepath.Join(dir, "b.slnx"))
		write(t, filepath.Join(dir, "A.SLNX"))
		write(t, filepath.Join(dir, "x.sln"))
		if err := os.Mkdir(filepath.Join(dir, "dir.slnx"), 0o755); err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(dir, "A.SLNX")
		if got := FindSolutionFile(dir); got != want {
			t.Fatalf("FindSolutionFile = %q, want %q", got, want)
		}
	})

	t.Run("sln fallback sorted ci", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		write(t, filepath.Join(dir, "z.sln"))
		write(t, filepath.Join(dir, "B.sln"))
		write(t, filepath.Join(dir, "A.SLN"))
		want := filepath.Join(dir, "A.SLN")
		if got := FindSolutionFile(dir); got != want {
			t.Fatalf("FindSolutionFile = %q, want %q", got, want)
		}
	})

	t.Run("none", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		write(t, filepath.Join(dir, "foo.slnx.bak"))
		if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, "sub", "inner.slnx"))
		if got := FindSolutionFile(dir); got != "" {
			t.Fatalf("FindSolutionFile = %q, want empty", got)
		}
		if got := FindSolutionFile(filepath.Join(dir, "missing")); got != "" {
			t.Fatalf("FindSolutionFile missing = %q, want empty", got)
		}
		if got := FindSolutionFile("   "); got != "" {
			t.Fatalf("FindSolutionFile blank = %q, want empty", got)
		}
	})
}

func TestListSubfolders(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, name := range []string{"Alpha", "beta", ".hidden", "notdir"} {
		path := filepath.Join(root, name)
		if name == "notdir" {
			if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeUnityProject(t, filepath.Join(root, "Gamma"))
	// A file where the version file should be does not make a Unity project.
	if err := os.MkdirAll(filepath.Join(root, "Alpha", "ProjectSettings"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "Alpha", "ProjectSettings", "ProjectVersion.txt"), 0o755); err != nil {
		t.Fatal(err)
	}

	parent, entries := ListSubfolders(root)
	wantParent := filepath.Dir(root)
	if parent != wantParent {
		t.Fatalf("parent = %q, want %q", parent, wantParent)
	}
	want := []Subfolder{
		{Name: "Alpha", Path: filepath.Join(root, "Alpha"), IsUnity: false},
		{Name: "beta", Path: filepath.Join(root, "beta"), IsUnity: false},
		{Name: "Gamma", Path: filepath.Join(root, "Gamma"), IsUnity: true},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("entries = %#v, want %#v", entries, want)
	}

	_, trailing := ListSubfolders(root + string(os.PathSeparator))
	if !reflect.DeepEqual(trailing, want) {
		t.Fatalf("trailing slash entries = %#v, want %#v", trailing, want)
	}

	parent, missing := ListSubfolders(filepath.Join(root, "missing"))
	if len(missing) != 0 || missing == nil {
		t.Fatalf("missing dir entries = %#v, want non-nil empty", missing)
	}
	if parent != root {
		t.Fatalf("missing dir parent = %q, want %q", parent, root)
	}

	parent, empty := ListSubfolders("   ")
	if parent != "" || len(empty) != 0 {
		t.Fatalf("blank dir = %q, %#v", parent, empty)
	}
}
