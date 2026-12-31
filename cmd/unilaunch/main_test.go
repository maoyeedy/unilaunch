package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/maoyeedy/unilaunch/internal/cli"
	"github.com/maoyeedy/unilaunch/internal/core"
)

const projectsJSON = "{\"success\":true,\"command\":\"projects list\",\"data\":{\"items\":[" +
	"{\"title\":\"Alpha\",\"path\":\"C:/Projects/Alpha\",\"version\":\"6000.3.27f1\",\"lastModified\":1798356811234,\"isFavorite\":false,\"missing\":false,\"renderPipeline\":\"URP\",\"repositoryName\":\"alpha-repo\",\"unknownNested\":{\"x\":1}}," +
	"{\"title\":\"\",\"path\":\"D:/Work/Beta\",\"version\":\"\",\"lastModified\":null,\"isFavorite\":true,\"missing\":false}" +
	"],\"total\":2,\"nextPage\":null,\"partial\":false},\"errors\":[],\"warnings\":[]}"

const editorsJSON = "{\"success\":true,\"command\":\"editors installed\",\"data\":{\"items\":[{\"version\":\"6000.3.27f1\",\"alias\":\"6.3.27f1\",\"architecture\":\"x86_64\",\"installed\":true,\"location\":\"C:/Unity/6000.3.27f1/Editor/Unity.exe\",\"modules\":\"Android, Web\",\"moduleNames\":[\"Android\",\"Web\"],\"default\":false}],\"total\":1},\"errors\":[],\"warnings\":[]}"

const runningJSON = "{\"success\":true,\"command\":\"editors running\",\"data\":{\"count\":0,\"instances\":[],\"items\":[],\"total\":0},\"errors\":[],\"warnings\":[]}"

type runnerFunc func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error)

type fakeRunner struct {
	mu    sync.Mutex
	calls [][]string
	fn    runnerFunc
}

func (f *fakeRunner) Run(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
	f.mu.Lock()
	f.calls = append(f.calls, append([]string(nil), args...))
	f.mu.Unlock()
	if f.fn != nil {
		return f.fn(ctx, exe, args)
	}
	return standardReply(ctx, args)
}

func (f *fakeRunner) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func standardReply(_ context.Context, args []string) ([]byte, []byte, int, error) {
	switch {
	case len(args) > 0 && args[0] == "projects":
		return []byte(projectsJSON), nil, 0, nil
	case len(args) > 1 && args[0] == "editors" && args[1] == "-i":
		return []byte(editorsJSON), nil, 0, nil
	case len(args) > 1 && args[0] == "editors" && args[1] == "running":
		return []byte(runningJSON), nil, 0, nil
	}
	return []byte("{\"success\":true,\"data\":null,\"errors\":[],\"warnings\":[]}"), nil, 0, nil
}

func baseDeps(fr *fakeRunner) deps {
	return deps{
		lookPath:  func() string { return "unity" },
		newRunner: func() core.Runner { return fr },
		stdinTTY:  func(io.Reader) bool { return true },
		stdoutTTY: func(io.Writer) bool { return true },
		runTUI: func(context.Context, *core.Client, core.Snapshot) error {
			return nil
		},
		pick: func(context.Context, io.Writer, core.Snapshot, string) (core.Project, bool, error) {
			return core.Project{}, false, nil
		},
		openURL:    func(string) error { return nil },
		preloadCtx: func(parent context.Context) (context.Context, func()) { return context.WithCancel(parent) },
	}
}

func TestHelpAndVersionNeedNoCLI(t *testing.T) {
	t.Parallel()
	fr := &fakeRunner{}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"help", []string{"--help"}, "Usage:"},
		{"short help", []string{"-h"}, "Usage:"},
		{"version", []string{"--version"}, cli.VersionLine() + "\n"},
		{"short version", []string{"-v"}, cli.VersionLine() + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := baseDeps(fr)
			d.lookPath = func() string { t.Fatal("lookPath called for help/version"); return "" }
			var stdout, stderr bytes.Buffer
			if code := run(context.Background(), tc.args, strings.NewReader(""), &stdout, &stderr, d); code != 0 {
				t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.want) {
				t.Fatalf("stdout = %q, want substring %q", stdout.String(), tc.want)
			}
		})
	}
}

func TestUnknownOption(t *testing.T) {
	t.Parallel()
	fr := &fakeRunner{}
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"--bogus"}, strings.NewReader(""), &stdout, &stderr, baseDeps(fr))
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "Error: Unknown option: --bogus") || !strings.Contains(stderr.String(), "Usage:") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if fr.callCount() != 0 {
		t.Fatalf("runner called %d times, want 0", fr.callCount())
	}
}

func TestMissingUnityCLI(t *testing.T) {
	t.Parallel()
	fr := &fakeRunner{}
	d := baseDeps(fr)
	d.lookPath = func() string { return "" }
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), nil, strings.NewReader(""), &stdout, &stderr, d)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "https://docs.unity.com/en-us/unity-cli/use-unity-cli") ||
		!strings.Contains(stderr.String(), "irm https://unity.com/install.ps1 | iex") ||
		!strings.Contains(stderr.String(), "curl -fsSL https://unity.com/install.sh | bash") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if fr.callCount() != 0 {
		t.Fatalf("runner called %d times, want 0", fr.callCount())
	}
}

func TestPlainOutput(t *testing.T) {
	t.Parallel()
	fr := &fakeRunner{}
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"--no-tui"}, strings.NewReader(""), &stdout, &stderr, baseDeps(fr))
	if code != 0 {
		t.Fatalf("exit = %d, stderr=%q", code, stderr.String())
	}
	want := "Beta | unknown | FAVORITE | D:/Work/Beta\nAlpha | 6000.3.27f1 | OK | C:/Projects/Alpha\n"
	if stdout.String() != want {
		t.Fatalf("stdout = %q, want %q", stdout.String(), want)
	}
	fr.mu.Lock()
	calls := append([][]string(nil), fr.calls...)
	fr.mu.Unlock()
	if len(calls) != 1 {
		t.Fatalf("calls = %v, want 1", calls)
	}
	wantArgs := []string{"projects", "--all", "--json", "--no-banner", "--non-interactive", "--no-pager", "--no-color"}
	if strings.Join(calls[0], "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("args = %v, want %v", calls[0], wantArgs)
	}
}

func TestJSONOutput(t *testing.T) {
	t.Parallel()
	fr := &fakeRunner{}
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"--json"}, strings.NewReader(""), &stdout, &stderr, baseDeps(fr))
	if code != 0 {
		t.Fatalf("exit = %d, stderr=%q", code, stderr.String())
	}
	out := stdout.String()
	if !strings.HasSuffix(out, "]\n") {
		t.Fatalf("output missing trailing newline: %q", out)
	}
	if !strings.Contains(out, "\"lastModified\": null") {
		t.Fatalf("null lastModified not serialized:\n%s", out)
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
	if items[0]["title"] != "" || items[0]["path"] != "D:/Work/Beta" {
		t.Fatalf("first item = %v", items[0])
	}
	if _, ok := items[0]["Running"]; ok {
		t.Fatalf("derived field leaked into JSON: %v", items[0])
	}
	if items[1]["title"] != "Alpha" || items[1]["lastModified"] != float64(1798356811234) {
		t.Fatalf("second item = %v", items[1])
	}
}

func TestPlainCLIError(t *testing.T) {
	t.Parallel()
	fr := &fakeRunner{fn: func(context.Context, string, []string) ([]byte, []byte, int, error) {
		return []byte("{\"success\":false,\"command\":\"projects list\",\"data\":null,\"errors\":[{\"code\":\"HUB_LOCKED\",\"message\":\"Database is busy\"}],\"warnings\":[]}"), nil, 6, nil
	}}
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"--no-tui"}, strings.NewReader(""), &stdout, &stderr, baseDeps(fr))
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if got, want := stderr.String(), "Error: [HUB_LOCKED] Database is busy\n"; got != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}
}

func TestTUIRejectsRedirectedStreams(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		stdinTTY  bool
		stdoutTTY bool
	}{
		{"stdin redirected", false, true},
		{"stdout redirected", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fr := &fakeRunner{}
			d := baseDeps(fr)
			d.stdinTTY = func(io.Reader) bool { return tc.stdinTTY }
			d.stdoutTTY = func(io.Writer) bool { return tc.stdoutTTY }
			d.runTUI = func(context.Context, *core.Client, core.Snapshot) error {
				t.Fatal("runTUI called for redirected streams")
				return nil
			}
			var stdout, stderr bytes.Buffer
			code := run(context.Background(), nil, strings.NewReader(""), &stdout, &stderr, d)
			if code != 1 {
				t.Fatalf("exit = %d, want 1", code)
			}
			if stderr.String() != redirectedMessage {
				t.Fatalf("stderr = %q, want %q", stderr.String(), redirectedMessage)
			}
			if fr.callCount() != 0 {
				t.Fatalf("runner called %d times, want 0", fr.callCount())
			}
		})
	}
}

func TestPreloadCancelledExit130(t *testing.T) {
	t.Parallel()
	fr := &fakeRunner{fn: func(ctx context.Context, _ string, _ []string) ([]byte, []byte, int, error) {
		return nil, nil, -1, ctx.Err()
	}}
	d := baseDeps(fr)
	d.preloadCtx = func(parent context.Context) (context.Context, func()) {
		ctx, cancel := context.WithCancel(parent)
		cancel()
		return ctx, func() {}
	}
	d.runTUI = func(context.Context, *core.Client, core.Snapshot) error {
		t.Fatal("runTUI called after cancelled preload")
		return nil
	}
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), nil, strings.NewReader(""), &stdout, &stderr, d)
	if code != 130 {
		t.Fatalf("exit = %d, want 130; stderr=%q", code, stderr.String())
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("stdout=%q stderr=%q, want both empty", stdout.String(), stderr.String())
	}
}

func TestTUIPreloadsAndPrintsNothing(t *testing.T) {
	t.Parallel()
	fr := &fakeRunner{}
	d := baseDeps(fr)
	d.runTUI = func(_ context.Context, client *core.Client, snap core.Snapshot) error {
		if client == nil {
			t.Fatal("client is nil")
		}
		if snap.ProjectsErr != nil || snap.EditorsErr != nil || snap.RunningErr != nil {
			t.Fatalf("unexpected preload errors: %v / %v / %v", snap.ProjectsErr, snap.EditorsErr, snap.RunningErr)
		}
		if len(snap.Projects) != 2 || len(snap.Editors) != 1 || len(snap.Running) != 0 {
			t.Fatalf("preload = %d projects, %d editors, %d running", len(snap.Projects), len(snap.Editors), len(snap.Running))
		}
		return nil
	}
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), nil, strings.NewReader(""), &stdout, &stderr, d)
	if code != 0 {
		t.Fatalf("exit = %d, stderr=%q", code, stderr.String())
	}
	if got, want := stdout.String(), ""; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if fr.callCount() != 3 {
		t.Fatalf("preload runner calls = %d, want 3", fr.callCount())
	}
}

func TestTUIErrorAndCanceled(t *testing.T) {
	t.Parallel()
	t.Run("error", func(t *testing.T) {
		t.Parallel()
		fr := &fakeRunner{}
		d := baseDeps(fr)
		d.runTUI = func(context.Context, *core.Client, core.Snapshot) error {
			return errors.New("boom")
		}
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), nil, strings.NewReader(""), &stdout, &stderr, d)
		if code != 1 || stderr.String() != "Error: boom\n" {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
	})
	t.Run("canceled", func(t *testing.T) {
		t.Parallel()
		fr := &fakeRunner{}
		d := baseDeps(fr)
		d.runTUI = func(context.Context, *core.Client, core.Snapshot) error {
			return context.Canceled
		}
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), nil, strings.NewReader(""), &stdout, &stderr, d)
		if code != 130 || stderr.Len() != 0 {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
	})
}

func TestNameLaunchesTheOnlyMatch(t *testing.T) {
	t.Parallel()
	running := `{"success":true,"data":{"items":[{"projectPath":"C:/Projects/Alpha","version":"6000.3.27f1","pid":77,"state":"ready"}]}}`
	for _, tc := range []struct {
		name, query, running string
		terminal             bool
		out                  string
		code                 int
		asked                string // name the picker was opened with
		stderrHas            string
	}{
		{name: "confirm full name", query: "Alpha", terminal: true, asked: "confirm:Alpha", out: "Launched Alpha (6000.3.27f1)\n"},
		{name: "confirm full name any case", query: "alpha", asked: "", out: "Launched Alpha (6000.3.27f1)\n"},
		{name: "switch on confirmed full name", query: "alpha", running: running, out: "Switched to Alpha\n"},
		{name: "partial opens picker in a terminal", query: "alp", terminal: true, asked: "alp", out: "Launched Beta\n"},
		{name: "cancelled picker", query: "ph", terminal: true, asked: "ph", code: 130},
		{name: "none", query: "zzz", terminal: true, code: 1, stderrHas: "no project named"},
		{name: "partial without a terminal never launches", query: "alp", code: 1, stderrHas: "matching projects:\n  Alpha"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fr := &fakeRunner{fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
				if tc.running != "" && len(args) > 1 && args[1] == "running" {
					return []byte(tc.running), nil, 0, nil
				}
				return standardReply(ctx, args)
			}}
			d := baseDeps(fr)
			asked, focused := "", 0
			d.stdinTTY = func(io.Reader) bool { return tc.terminal }
			d.confirm = func(_ context.Context, _ io.Reader, _ io.Writer, proj core.Project) (bool, error) {
				asked = "confirm:" + proj.DisplayTitle()
				return tc.code == 0, nil
			}
			d.focus = func(pid int) error { focused = pid; return nil }
			d.runTUI = func(context.Context, *core.Client, core.Snapshot) error {
				t.Error("a name must not open the full screen")
				return nil
			}
			d.pick = func(_ context.Context, _ io.Writer, snap core.Snapshot, query string) (core.Project, bool, error) {
				asked = query
				return snap.Projects[1], tc.code == 0, nil
			}
			var stdout, stderr bytes.Buffer
			code := run(context.Background(), []string{tc.query}, strings.NewReader(""), &stdout, &stderr, d)
			if code != tc.code || stdout.String() != tc.out || asked != tc.asked {
				t.Errorf("code %d, out %q, asked %q, stderr %q", code, stdout.String(), asked, stderr.String())
			}
			if (focused == 77) != (tc.running != "") {
				t.Errorf("focused %d", focused)
			}
			if tc.stderrHas != "" && !strings.Contains(stderr.String(), tc.stderrHas) {
				t.Errorf("stderr %q, want it to contain %q", stderr.String(), tc.stderrHas)
			}
		})
	}
}
