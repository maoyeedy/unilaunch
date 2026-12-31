package core

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

var (
	benchProjectsSink []Project
	benchSnapSink     Snapshot
	benchStringSink   string
	benchIntSink      int
	benchBoolSink     bool
)

func benchProjectsJSON(n int) []byte {
	var b strings.Builder
	b.Grow(n * 280)
	b.WriteString(`{"success":true,"command":"projects --all","data":{"items":[`)
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"title":"Project %d","path":"C:\\Projects\\Project%d","version":"6000.3.27f1","architecture":"x86_64","changeset":"abc123","lastModified":%d,"isFavorite":%t,"missing":%t,"renderPipeline":"URP","buildTarget":"StandaloneWindows64","vcsProvider":"git","organizationName":"acme","repositoryName":"repo-%d","projectPathInsideRepository":"Unity"}`,
			i, i, 1700000000000+int64(i), i%10 == 0, i%50 == 0, i%7)
	}
	b.WriteString(`]},"errors":[],"warnings":[]}`)
	return []byte(b.String())
}

func benchEditorsJSON(n int) []byte {
	var b strings.Builder
	b.Grow(n * 160)
	b.WriteString(`{"success":true,"data":{"items":[`)
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"version":"6000.%d.1f1","alias":"","architecture":"x86_64","installed":true,"location":"C:\\Program Files\\Unity\\Hub\\Editor\\6000.%d.1f1","modules":"core","moduleNames":["core"],"default":%t}`,
			i, i, i == 0)
	}
	b.WriteString(`]}}`)
	return []byte(b.String())
}

func benchRunningJSON(n int) []byte {
	var b strings.Builder
	b.Grow(n * 100)
	b.WriteString(`{"success":true,"data":{"count":`)
	fmt.Fprintf(&b, "%d", n)
	b.WriteString(`,"items":[`)
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"projectPath":"C:\\Projects\\Project%d","version":"6000.%d.1f1","pid":%d,"state":"running"}`, i, i%10, 1000+i)
	}
	b.WriteString(`]}}`)
	return []byte(b.String())
}

func mustParseBenchProjects(b *testing.B, n int) []Project {
	b.Helper()
	projects, err := ParseProjects(benchProjectsJSON(n))
	if err != nil {
		b.Fatalf("ParseProjects(%d): %v", n, err)
	}
	return projects
}

func BenchmarkParseProjects(b *testing.B) {
	for _, n := range []int{1, 50, 500} {
		n := n
		b.Run(fmt.Sprintf("%d", n), func(b *testing.B) {
			data := benchProjectsJSON(n)
			b.ReportAllocs()
			for b.Loop() {
				projects, err := ParseProjects(data)
				if err != nil {
					b.Fatal(err)
				}
				benchProjectsSink = projects
			}
		})
	}
}

func BenchmarkFilter(b *testing.B) {
	for _, n := range []int{500, 5000} {
		n := n
		projects := mustParseBenchProjects(b, n)
		b.Run(fmt.Sprintf("%d/lower", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchProjectsSink = Filter(projects, "project 1")
			}
		})
		b.Run(fmt.Sprintf("%d/upper", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchProjectsSink = Filter(projects, "Project 1")
			}
		})
	}
}

func BenchmarkSortIndices500(b *testing.B) {
	all := mustParseBenchProjects(b, 500)
	base := make([]int, len(all))
	for i := range base {
		base[i] = len(all) - 1 - i
	}
	indices := make([]int, len(all))
	b.ReportAllocs()
	for b.Loop() {
		copy(indices, base)
		SortIndices(indices, all, SortRecent, true)
		benchIntSink = indices[0]
	}
}

func BenchmarkFormatPlain500(b *testing.B) {
	projects := mustParseBenchProjects(b, 500)
	b.ReportAllocs()
	for b.Loop() {
		benchStringSink = FormatPlain(projects)
	}
}

func BenchmarkCorrelate(b *testing.B) {
	projects := mustParseBenchProjects(b, 500)
	editors, err := ParseEditors(benchEditorsJSON(20))
	if err != nil {
		b.Fatal(err)
	}
	running, err := ParseRunningEditors(benchRunningJSON(50))
	if err != nil {
		b.Fatal(err)
	}
	snap := Snapshot{Projects: projects, Editors: editors, Running: running}
	b.ReportAllocs()
	for b.Loop() {
		snap.Correlate()
		benchBoolSink = snap.Projects[0].Running
	}
}

type benchRunner struct {
	projects []byte
	editors  []byte
	running  []byte
}

func (r benchRunner) Run(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
	if len(args) == 0 {
		return nil, nil, 1, nil
	}
	switch args[0] {
	case "projects":
		return r.projects, nil, 0, nil
	case "editors":
		if len(args) > 1 && args[1] == "-i" {
			return r.editors, nil, 0, nil
		}
		return r.running, nil, 0, nil
	}
	return nil, nil, 1, nil
}

func BenchmarkLoadFakeRunner(b *testing.B) {
	runner := benchRunner{
		projects: benchProjectsJSON(50),
		editors:  benchEditorsJSON(10),
		running:  benchRunningJSON(5),
	}
	client := NewClient("unity", runner)
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		benchSnapSink = Load(ctx, client)
	}
}
