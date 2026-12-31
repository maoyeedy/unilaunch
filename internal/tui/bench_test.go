package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/maoyeedy/unilaunch/internal/core"
)

func benchSnapshot(n int) core.Snapshot {
	now := defaultNow()
	projects := make([]core.Project, 0, n)
	for i := 0; i < n; i++ {
		projects = append(projects, core.Project{
			Title:          fmt.Sprintf("Project %03d", i),
			Path:           fmt.Sprintf("/home/tester/UnityProjects/Project%03d", i),
			Version:        "6000.0.32f1",
			RenderPipeline: "URP",
			BuildTarget:    "StandaloneWindows64",
			IsFavorite:     i%7 == 0,
			LastModified:   ago(now, time.Duration(i+1)*time.Hour),
		})
	}
	editors := []core.Editor{
		{Version: "6000.0.32f1", Architecture: "x86_64", Location: "/home/tester/Unity/Hub/Editor/6000.0.32f1", Modules: "Windows Build Support"},
	}
	return core.Snapshot{Projects: projects, Editors: editors, LoadedAt: now}
}

func BenchmarkRenderProjects500(b *testing.B) {
	f := newFixture(&testing.T{}, benchSnapshot(500))
	f.resize(120, 40)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = f.m.View().Content
	}
}

func BenchmarkUpdateNavigation(b *testing.B) {
	f := newFixture(&testing.T{}, benchSnapshot(500))
	f.resize(120, 40)
	down := testKey("down")
	up := testKey("up")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		msg := down
		if i%2 == 1 {
			msg = up
		}
		nm, _ := f.m.Update(msg)
		f.m = nm.(Model)
	}
}
