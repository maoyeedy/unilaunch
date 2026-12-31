package core

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestFormatPlain(t *testing.T) {
	t.Parallel()
	projects := []Project{
		{
			Title:      "My\x1b[31mGame\x1b[0m",
			Path:       `C:\Projects\P1`,
			Version:    "6000.3.27f1",
			IsFavorite: true,
		},
		{
			Title:      "",
			Path:       "/a/b/Proj/",
			Version:    "  ",
			Missing:    true,
			IsFavorite: true,
		},
		{
			Title:   "Bad\x1b[0m\x07",
			Path:    "/p\x1b]0;x\x07q",
			Version: "1\x1b[0m",
		},
	}
	want := "MyGame | 6000.3.27f1 | FAVORITE | C:\\Projects\\P1\n" +
		"Proj | unknown | MISSING | /a/b/Proj/\n" +
		"Bad | 1 | OK | /pq\n"
	if got := FormatPlain(projects); got != want {
		t.Fatalf("FormatPlain = %q, want %q", got, want)
	}
	if got := FormatPlain(nil); got != "" {
		t.Fatalf("FormatPlain(nil) = %q, want empty", got)
	}
	if got := FormatPlain([]Project{}); got != "" {
		t.Fatalf("FormatPlain(empty) = %q, want empty", got)
	}
}

func TestFormatJSONFieldOrderAndValues(t *testing.T) {
	t.Parallel()
	project := Project{
		Title:                       "A",
		Path:                        "/p",
		Version:                     "6000.3.27f1",
		Architecture:                "x86_64",
		Changeset:                   "abc",
		LastModified:                nil,
		IsFavorite:                  true,
		Missing:                     false,
		RenderPipeline:              "URP",
		BuildTarget:                 "Standalone",
		VcsProvider:                 "git",
		OrganizationName:            "org",
		RepositoryName:              "repo",
		ProjectPathInsideRepository: "sub",
		Running:                     true,
		RunningPID:                  9,
		EditorInstalled:             true,
	}
	out, err := FormatJSON([]Project{project})
	if err != nil {
		t.Fatalf("FormatJSON error = %v", err)
	}
	if len(out) == 0 || out[len(out)-1] == '\n' {
		t.Fatalf("FormatJSON trailing newline or empty: %q", out)
	}
	if !strings.HasPrefix(string(out), "[\n  {\n") {
		t.Fatalf("FormatJSON prefix = %q", out[:min(20, len(out))])
	}
	s := string(out)
	keys := []string{
		`"title"`, `"path"`, `"version"`, `"architecture"`, `"changeset"`,
		`"lastModified"`, `"isFavorite"`, `"missing"`, `"renderPipeline"`,
		`"buildTarget"`, `"vcsProvider"`, `"organizationName"`, `"repositoryName"`,
		`"projectPathInsideRepository"`,
	}
	last := -1
	for _, key := range keys {
		idx := strings.Index(s, key)
		if idx <= last {
			t.Fatalf("key %s missing or out of order in %s", key, s)
		}
		last = idx
	}
	for _, absent := range []string{"Running", "RunningPID", "EditorInstalled", "displayTitle", "searchKey"} {
		if strings.Contains(s, absent) {
			t.Fatalf("JSON leaked derived field %q: %s", absent, s)
		}
	}
	if !strings.Contains(s, `"lastModified": null`) {
		t.Fatalf("JSON missing null lastModified: %s", s)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatalf("FormatJSON output invalid JSON: %v\n%s", err, out)
	}
	if len(decoded) != 1 || decoded[0]["title"] != "A" {
		t.Fatalf("decoded = %#v", decoded)
	}
	if v, ok := decoded[0]["lastModified"]; !ok || v != nil {
		t.Fatalf("decoded lastModified = %#v, ok=%v", v, ok)
	}
}

func TestFormatJSONEscapingAndEmpty(t *testing.T) {
	t.Parallel()
	out, err := FormatJSON([]Project{{
		Title:        `<b>&"quote"</b>` + "\n" + "line",
		Path:         `/p\t`,
		Version:      "1",
		LastModified: i64(123),
	}})
	if err != nil {
		t.Fatalf("FormatJSON error = %v", err)
	}
	s := string(out)
	if !strings.Contains(s, `<b>&\"quote\"</b>\nline`) {
		t.Fatalf("HTML should not be escaped and quotes/newline escaped: %s", s)
	}
	if !strings.Contains(s, `"lastModified": 123`) {
		t.Fatalf("lastModified value missing: %s", s)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}

	for _, in := range [][]Project{nil, {}} {
		empty, err := FormatJSON(in)
		if err != nil {
			t.Fatalf("FormatJSON empty error = %v", err)
		}
		if string(empty) != "[]" {
			t.Fatalf("FormatJSON empty = %q, want []", empty)
		}
	}
}

func TestFormatRelativeTime(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		epochMs *int64
		want    string
	}{
		{"nil", nil, ""},
		{"future", i64(now.Add(time.Second).UnixMilli()), "just now"},
		{"zero delta", i64(now.UnixMilli()), "just now"},
		{"45s", i64(now.Add(-45 * time.Second).UnixMilli()), "just now"},
		{"59.999s", i64(now.Add(-60*time.Second + time.Millisecond).UnixMilli()), "just now"},
		{"60s", i64(now.Add(-60 * time.Second).UnixMilli()), "1m ago"},
		{"5m", i64(now.Add(-5 * time.Minute).UnixMilli()), "5m ago"},
		{"59m", i64(now.Add(-59 * time.Minute).UnixMilli()), "59m ago"},
		{"60m", i64(now.Add(-60 * time.Minute).UnixMilli()), "1h ago"},
		{"3h", i64(now.Add(-3 * time.Hour).UnixMilli()), "3h ago"},
		{"23h", i64(now.Add(-23 * time.Hour).UnixMilli()), "23h ago"},
		{"24h", i64(now.Add(-24 * time.Hour).UnixMilli()), "1d ago"},
		{"4d", i64(now.Add(-4 * 24 * time.Hour).UnixMilli()), "4d ago"},
		{"30d", i64(now.Add(-30 * 24 * time.Hour).UnixMilli()), "30d ago"},
		{"31d", i64(now.Add(-31 * 24 * time.Hour).UnixMilli()), "1mo ago"},
		{"364d", i64(now.Add(-364 * 24 * time.Hour).UnixMilli()), "12mo ago"},
		{"789d", i64(now.Add(-789 * 24 * time.Hour).UnixMilli()), "2y ago"},
		{"below min", i64(minUnixMillis - 1), ""},
		{"above max", i64(maxUnixMillis + 1), ""},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := FormatRelativeTime(tt.epochMs, now); got != tt.want {
				t.Fatalf("FormatRelativeTime = %q, want %q", got, tt.want)
			}
		})
	}
	if got := FormatRelativeTime(i64(minUnixMillis), now); !strings.HasSuffix(got, "y ago") {
		t.Fatalf("min epoch result = %q, want years", got)
	}
	if got := FormatRelativeTime(i64(maxUnixMillis), now); got != "just now" {
		t.Fatalf("max epoch result = %q, want just now", got)
	}
	zoned := now.In(time.FixedZone("X", 3600))
	if got := FormatRelativeTime(i64(now.Add(-5*time.Minute).UnixMilli()), zoned); got != "5m ago" {
		t.Fatalf("zoned now result = %q, want 5m ago", got)
	}
}

func TestDisplayNames(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"URP": "URP", "BUILT_IN": "Built-in", "Unknown": "", "": "", "Custom": "Custom"} {
		if got := PipelineName(in); got != want {
			t.Errorf("PipelineName(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"StandaloneWindows64": "Windows 64-bit", "StandaloneOSX": "macOS", "WebGL": "Web", "Android": "Android", "": ""} {
		if got := PlatformName(in); got != want {
			t.Errorf("PlatformName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEditorNames(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		e             Editor
		name, modules string
	}{
		{Editor{Version: "6000.3.27f1", Alias: "6.3.27f1", ModuleNames: []string{"Android", "Web"}}, "Unity 6.3 (6000.3.27f1)", "Android, Web"},
		{Editor{Version: "2022.3.62f3", Modules: "WebGL"}, "Unity 2022.3 (2022.3.62f3)", "Web"},
		{Editor{Version: "custom"}, "Unity custom", ""},
	} {
		if got := EditorName(tt.e); got != tt.name {
			t.Errorf("EditorName = %q, want %q", got, tt.name)
		}
		if got := ModuleNames(tt.e); got != tt.modules {
			t.Errorf("ModuleNames = %q, want %q", got, tt.modules)
		}
	}
}
