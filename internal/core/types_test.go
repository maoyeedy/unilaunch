package core

import (
	"errors"
	"testing"
)

func TestProjectDisplayTitleFallback(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		title string
		path  string
		want  string
	}{
		{"title wins", "My Game", "/ignored/path", "My Game"},
		{"title whitespace fallback", "   ", "/x/y/Proj/", "Proj"},
		{"windows path base", "", `C:\Projects\Game\`, "Game"},
		{"unix path base", "", "/a/b/c/", "c"},
		{"no separator", "", "plain", "plain"},
		{"empty", "", "", ""},
		{"only slashes", "", "/", ""},
		{"mixed separators", "", `a/b\c`, "c"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := Project{Title: tt.title, Path: tt.path}
			if got := p.DisplayTitle(); got != tt.want {
				t.Fatalf("DisplayTitle() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCorrelate(t *testing.T) {
	t.Parallel()
	pid1, pid2, pid3 := 101, 202, 303
	snap := Snapshot{
		Projects: []Project{
			{Path: `C:\Games\P`, Version: "6000.3.27f1"},
			{Path: "C:/Games/Q/", Version: "2022.3.1f1"},
			{Path: "", Version: "6000.3.27f1"},
			{Path: "C:/Games/R", Version: "  "},
		},
		Editors: []Editor{
			{Version: "6000.3.27f1", Installed: false},
			{Version: " "},
			{Version: "2022.3.1F1", Installed: true},
			{Version: ""},
		},
		Running: []RunningEditor{
			{ProjectPath: `C:\Games\P`, Version: "6000.3.27f1", PID: &pid1, State: "running"},
			{ProjectPath: "C:/Games/P/", Version: "6000.3.27f1", PID: &pid2},
			{ProjectPath: "", Version: "6000.3.27f1", PID: &pid3},
			{ProjectPath: "C:/Games/Q", Version: "2022.3.1F1", PID: nil},
			{ProjectPath: "C:/Games/Unmatched", Version: "6000.3.27f1"},
		},
	}
	snap.Correlate()

	if !snap.Projects[0].Running || snap.Projects[0].RunningPID != 202 {
		t.Fatalf("project 0 running = %v pid %d, want true/202 (last wins)", snap.Projects[0].Running, snap.Projects[0].RunningPID)
	}
	if !snap.Projects[0].EditorInstalled {
		t.Fatal("project 0 EditorInstalled = false, want true")
	}
	if !snap.Projects[1].Running || snap.Projects[1].RunningPID != 0 {
		t.Fatalf("project 1 running = %v pid %d, want true/0", snap.Projects[1].Running, snap.Projects[1].RunningPID)
	}
	if !snap.Projects[1].EditorInstalled {
		t.Fatal("project 1 EditorInstalled = false, want true (case-insensitive)")
	}
	if snap.Projects[2].Running || snap.Projects[2].RunningPID != 0 {
		t.Fatalf("project 2 running = %v pid %d, want false/0", snap.Projects[2].Running, snap.Projects[2].RunningPID)
	}
	if !snap.Projects[2].EditorInstalled {
		t.Fatal("project 2 EditorInstalled = false, want true")
	}
	if snap.Projects[3].Running || snap.Projects[3].EditorInstalled {
		t.Fatalf("project 3 = %+v, want not running and not installed", snap.Projects[3])
	}

	wantEditorRunning := []bool{true, false, true, false}
	for i, want := range wantEditorRunning {
		if snap.Editors[i].Running != want {
			t.Fatalf("editor %d Running = %v, want %v", i, snap.Editors[i].Running, want)
		}
	}

	snap.Projects[0].Running = true
	snap.Projects[0].RunningPID = 999
	snap.Projects[0].EditorInstalled = true
	snap.Editors[0].Running = true
	snap.Running = nil
	snap.Editors = nil
	snap.Correlate()
	if snap.Projects[0].Running || snap.Projects[0].RunningPID != 0 || snap.Projects[0].EditorInstalled {
		t.Fatalf("Correlate did not reset project 0: %+v", snap.Projects[0])
	}
	if len(snap.Editors) != 0 {
		t.Fatal("editors should be empty")
	}
}

func TestCorrelateLastRunningNilPIDResetsPID(t *testing.T) {
	t.Parallel()
	pid := 55
	snap := Snapshot{
		Projects: []Project{{Path: "/p"}},
		Running: []RunningEditor{
			{ProjectPath: "/p", PID: &pid},
			{ProjectPath: "/p", PID: nil},
		},
	}
	snap.Correlate()
	if !snap.Projects[0].Running || snap.Projects[0].RunningPID != 0 {
		t.Fatalf("project = %+v, want running true pid 0", snap.Projects[0])
	}
}

func TestSnapshotLoadedFlags(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	snap := Snapshot{}
	if !snap.ProjectsLoaded() || !snap.EditorsLoaded() || !snap.RunningLoaded() {
		t.Fatal("zero snapshot should be loaded")
	}
	snap.ProjectsErr = boom
	snap.EditorsErr = boom
	snap.RunningErr = boom
	if snap.ProjectsLoaded() || snap.EditorsLoaded() || snap.RunningLoaded() {
		t.Fatal("errored snapshot should not be loaded")
	}
}

func TestSnapshotEditorInstalled(t *testing.T) {
	t.Parallel()
	snap := Snapshot{Editors: []Editor{
		{Version: "6000.3.27f1", Installed: false},
		{Version: "2022.3.1F1"},
		{Version: ""},
		{Version: "   "},
	}}
	tests := []struct {
		version string
		want    bool
	}{
		{"6000.3.27f1", true},
		{"6000.3.27F1", true},
		{"2022.3.1f1", true},
		{"", false},
		{"   ", false},
		{"2021.1.1f1", false},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.version, func(t *testing.T) {
			t.Parallel()
			if got := snap.EditorInstalled(tt.version); got != tt.want {
				t.Fatalf("EditorInstalled(%q) = %v, want %v", tt.version, got, tt.want)
			}
		})
	}
}
