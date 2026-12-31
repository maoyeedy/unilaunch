package tui

import (
	"context"
	"encoding/json"
	"flag"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

var updateGolden = flag.Bool("update", false, "update golden files")

func defaultNow() time.Time {
	return time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
}

type fakeCall struct {
	exe  string
	args []string
}

type fakeRunner struct {
	mu      sync.Mutex
	calls   []fakeCall
	handler func(args []string) (stdout, stderr []byte, exitCode int, err error)
}

func (f *fakeRunner) Run(_ context.Context, exe string, args []string) ([]byte, []byte, int, error) {
	f.mu.Lock()
	f.calls = append(f.calls, fakeCall{exe: exe, args: append([]string(nil), args...)})
	h := f.handler
	f.mu.Unlock()
	if h != nil {
		return h(args)
	}
	return defaultFakeResult(args), nil, 0, nil
}

func (f *fakeRunner) Calls() []fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]fakeCall, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *fakeRunner) SetHandler(h func(args []string) (stdout, stderr []byte, exitCode int, err error)) {
	f.mu.Lock()
	f.handler = h
	f.mu.Unlock()
}

func mustJSON(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}

func argsContain(args []string, seq ...string) bool {
	if len(seq) == 0 {
		return true
	}
	for i := 0; i+len(seq) <= len(args); i++ {
		ok := true
		for j := range seq {
			if args[i+j] != seq[j] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func defaultFakeResult(args []string) []byte {
	switch {
	case argsContain(args, "editors", "-i"):
		return mustJSON(map[string]any{"success": true, "command": "editors", "data": map[string]any{"items": []any{}}})
	case argsContain(args, "editors", "running"):
		return mustJSON(map[string]any{"success": true, "command": "editors", "data": map[string]any{"items": []any{}}})
	case argsContain(args, "projects", "--all"):
		return mustJSON(map[string]any{"success": true, "command": "projects", "data": map[string]any{"items": []any{}}})
	case argsContain(args, "projects", "remove"):
		return mustJSON(map[string]any{"success": true, "data": []any{map[string]any{"ok": true, "removed": true}}})
	default:
		return mustJSON(map[string]any{"success": true, "data": []any{map[string]any{"ok": true}}})
	}
}

func projectsEnvelope(projects []core.Project) []byte {
	return mustJSON(map[string]any{
		"success": true,
		"command": "projects",
		"data":    map[string]any{"items": projects},
	})
}

func editorsEnvelope(editors []core.Editor) []byte {
	return mustJSON(map[string]any{
		"success": true,
		"command": "editors",
		"data":    map[string]any{"items": editors},
	})
}

func cliFailure(message string) []byte {
	return mustJSON(map[string]any{
		"success": false,
		"errors":  []any{map[string]any{"code": "CLI_ERROR", "message": message}},
	})
}

type tickRequest struct {
	d  time.Duration
	fn func(time.Time) tea.Msg
}

type testTicker struct {
	mu   sync.Mutex
	reqs []tickRequest
}

func (tt *testTicker) tick(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
	tt.mu.Lock()
	tt.reqs = append(tt.reqs, tickRequest{d: d, fn: fn})
	tt.mu.Unlock()
	return nil
}

type testClock struct {
	t time.Time
}

func (c *testClock) Now() time.Time          { return c.t }
func (c *testClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

type fixture struct {
	t      *testing.T
	m      Model
	runner *fakeRunner
	client *core.Client
	ticker *testTicker
	clock  *testClock
	home   string
	ctx    context.Context
	cancel context.CancelFunc
}

func newFixture(t *testing.T, snap core.Snapshot, configure ...func(*modelConfig)) *fixture {
	t.Helper()
	runner := &fakeRunner{}
	client := core.NewClient("unity", runner)
	ticker := &testTicker{}
	clock := &testClock{t: defaultNow()}
	home := "/home/tester"
	cfg := modelConfig{
		tick: ticker.tick,
		now:  clock.Now,
		home: home,
		// A light terminal, where wrong greys show first.
		colors: ui.Colors{Profile: colorprofile.TrueColor, FG: lipgloss.Color("#4c4f69"), BG: lipgloss.Color("#eff1f5")},
	}
	for _, fn := range configure {
		if fn != nil {
			fn(&cfg)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := newModel(ctx, cancel, client, snap, cfg)
	return &fixture{
		t:      t,
		m:      m,
		runner: runner,
		client: client,
		ticker: ticker,
		clock:  clock,
		home:   cfg.home,
		ctx:    ctx,
		cancel: cancel,
	}
}

func (f *fixture) resize(w, h int) {
	f.send(tea.WindowSizeMsg{Width: w, Height: h})
}

func (f *fixture) send(msg tea.Msg) tea.Cmd {
	nm, cmd := f.m.Update(msg)
	f.m = nm.(Model)
	return cmd
}

func (f *fixture) key(name string) tea.Cmd {
	return f.send(testKey(name))
}

func (f *fixture) paste(text string) tea.Cmd {
	return f.send(tea.PasteMsg{Content: text})
}

func drainCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if _, ok := msg.(spinner.TickMsg); ok || msg == nil {
		return nil
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		out := make([]tea.Msg, 0)
		for _, c := range batch {
			out = append(out, drainCmd(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func (f *fixture) process(cmd tea.Cmd) []tea.Msg {
	var all []tea.Msg
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, msg := range drainCmd(c) {
			all = append(all, msg)
			next := f.send(msg)
			if next != nil {
				queue = append(queue, next)
			}
		}
	}
	return all
}

func (f *fixture) view() string {
	return f.m.View().Content
}

// keys presses space-separated keys.
func (f *fixture) keys(names string) {
	for _, k := range strings.Fields(names) {
		f.key(k)
	}
}

// zone returns where id is drawn and fails when it is not on screen.
func (f *fixture) zone(id string) image.Rectangle {
	f.t.Helper()
	r, ok := f.m.frame().Find(id)
	if !ok {
		f.t.Fatalf("%q is not on screen", id)
	}
	return r
}

// click presses the left button on a zone where the user would see it.
func (f *fixture) click(id string) tea.Cmd {
	f.t.Helper()
	r := f.zone(id)
	return f.send(tea.MouseClickMsg{X: r.Min.X + r.Dx()/2, Y: r.Min.Y, Button: tea.MouseLeft})
}

func (f *fixture) called(args ...string) bool {
	for _, c := range f.runner.Calls() {
		if argsContain(c.args, args...) {
			return true
		}
	}
	return false
}

func (f *fixture) noticeText() string {
	if f.m.notice == nil {
		return ""
	}
	return f.m.notice.text
}

// serve answers list calls with snap and every other call with success.
func (f *fixture) serve(snap core.Snapshot) {
	f.runner.SetHandler(func(args []string) ([]byte, []byte, int, error) {
		switch {
		case argsContain(args, "projects", "--all"):
			return projectsEnvelope(snap.Projects), nil, 0, nil
		case argsContain(args, "editors", "-i"):
			return editorsEnvelope(snap.Editors), nil, 0, nil
		}
		return defaultFakeResult(args), nil, 0, nil
	})
}

func testKey(name string) tea.KeyPressMsg {
	named := map[string]rune{
		"enter":     tea.KeyEnter,
		"esc":       tea.KeyEscape,
		"tab":       tea.KeyTab,
		"up":        tea.KeyUp,
		"down":      tea.KeyDown,
		"left":      tea.KeyLeft,
		"right":     tea.KeyRight,
		"home":      tea.KeyHome,
		"end":       tea.KeyEnd,
		"pgup":      tea.KeyPgUp,
		"pgdown":    tea.KeyPgDown,
		"backspace": tea.KeyBackspace,
		"delete":    tea.KeyDelete,
	}
	if code, ok := named[name]; ok {
		return tea.KeyPressMsg(tea.Key{Code: code})
	}
	switch name {
	case "space":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeySpace, Text: " "})
	case "shift+tab":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyTab, Mod: tea.ModShift})
	case "shift+f10":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyF10, Mod: tea.ModShift})
	case "ctrl+u":
		return tea.KeyPressMsg(tea.Key{Code: 'u', Mod: tea.ModCtrl})
	case "ctrl+k":
		return tea.KeyPressMsg(tea.Key{Code: 'k', Mod: tea.ModCtrl})
	case "ctrl+c":
		return tea.KeyPressMsg(tea.Key{Code: 'c', Mod: tea.ModCtrl})
	case "ctrl+q":
		return tea.KeyPressMsg(tea.Key{Code: 'q', Mod: tea.ModCtrl})
	}
	r, size := utf8.DecodeRuneInString(name)
	if size == len(name) && size > 0 {
		return tea.KeyPressMsg(tea.Key{Code: r, Text: name})
	}
	return tea.KeyPressMsg(tea.Key{Code: tea.KeyExtended, Text: name})
}

func intPtr(v int) *int                         { return &v }
func int64Ptr(v int64) *int64                   { return &v }
func ago(now time.Time, d time.Duration) *int64 { return int64Ptr(now.Add(-d).UnixMilli()) }

func goldenSnapshot() core.Snapshot {
	now := defaultNow()
	return core.Snapshot{
		Projects: []core.Project{
			{
				Title:            "Aurora",
				Path:             "/home/tester/UnityProjects/Aurora",
				Version:          "6000.0.32f1",
				RenderPipeline:   "URP",
				BuildTarget:      "StandaloneWindows64",
				IsFavorite:       true,
				LastModified:     ago(now, 2*time.Hour),
				OrganizationName: "acme",
				RepositoryName:   "aurora",
			},
			{
				Title:          "Bolt",
				Path:           "/home/tester/UnityProjects/Bolt",
				Version:        "2022.3.45f1",
				RenderPipeline: "Unknown",
				BuildTarget:    "Android",
				Missing:        true,
				LastModified:   ago(now, 50*time.Hour),
			},
			{
				Title:          "Cinder",
				Path:           "/home/tester/work/Cinder",
				Version:        "6000.0.32f1",
				RenderPipeline: "HDRP",
				BuildTarget:    "StandaloneOSX",
				LastModified:   ago(now, 10*time.Minute),
			},
			{
				Title:          "Drift",
				Path:           "/very/long/path/that/keeps/going/into/deep/folders/Drift",
				Version:        "6000.1.0f1",
				RenderPipeline: "",
				LastModified:   nil,
			},
			{
				Title:          "Echo",
				Path:           "/home/tester/UnityProjects/Echo",
				Version:        "",
				RenderPipeline: "Unknown",
				BuildTarget:    "WebGL",
				LastModified:   ago(now, 3*24*time.Hour),
			},
		},
		Editors: []core.Editor{
			{
				Version:      "6000.0.32f1",
				Architecture: "x86_64",
				Installed:    true,
				Location:     "/home/tester/Unity/Hub/Editor/6000.0.32f1",
				Modules:      "Android, Web",
				ModuleNames:  []string{"Android", "Web"},
				Alias:        "6.0.32f1",
				IsDefault:    true,
			},
			{
				Version:      "2022.3.45f1",
				Architecture: "arm64",
				Installed:    true,
				Location:     "/opt/unity/2022.3.45f1",
				Modules:      "",
			},
		},
		Running: []core.RunningEditor{
			{ProjectPath: "/home/tester/UnityProjects/Aurora", Version: "6000.0.32f1", PID: intPtr(4321)},
		},
		LoadedAt: now,
	}
}

func stripFrame(content string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(ansi.Strip(line), " ")
	}
	return strings.Join(lines, "\n") + "\n"
}

func assertFrameSize(t *testing.T, content string, w, h int) {
	t.Helper()
	lines := strings.Split(content, "\n")
	if len(lines) != h {
		t.Fatalf("frame has %d lines, want %d", len(lines), h)
	}
	for i, line := range lines {
		if got := ansi.StringWidth(line); got > w {
			t.Fatalf("line %d width %d, over %d: %q", i, got, w, ansi.Strip(line))
		}
	}
}

func checkGolden(t *testing.T, name, content string, w, h int) {
	t.Helper()
	assertFrameSize(t, content, w, h)
	got := stripFrame(content)
	path := filepath.Join("testdata", "golden", name+".golden")
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s (run go test ./internal/tui -update): %v", name, err)
	}
	if got != string(want) {
		gotLines := strings.Split(got, "\n")
		wantLines := strings.Split(string(want), "\n")
		for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
			var g, wv string
			if i < len(gotLines) {
				g = gotLines[i]
			}
			if i < len(wantLines) {
				wv = wantLines[i]
			}
			if g != wv {
				t.Fatalf("golden %s mismatch at line %d\n got: %q\nwant: %q", name, i, g, wv)
			}
		}
		t.Fatalf("golden %s mismatch", name)
	}
}

func requireContains(t *testing.T, haystack, needle, label string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Fatalf("%s: missing %q in:\n%s", label, needle, haystack)
	}
}

func requireNotContains(t *testing.T, haystack, needle, label string) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		t.Fatalf("%s: unexpected %q in:\n%s", label, needle, haystack)
	}
}
