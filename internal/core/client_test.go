package core

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

type recordedCall struct {
	exe  string
	args []string
}

type fakeRunner struct {
	mu    sync.Mutex
	calls []recordedCall
	fn    func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error)
}

func (f *fakeRunner) Run(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
	f.mu.Lock()
	f.calls = append(f.calls, recordedCall{exe: exe, args: append([]string(nil), args...)})
	f.mu.Unlock()
	if f.fn != nil {
		return f.fn(ctx, exe, args)
	}
	return []byte(`{"success":true,"data":{"items":[]}}`), nil, 0, nil
}

func (f *fakeRunner) snapshotCalls() []recordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedCall, len(f.calls))
	copy(out, f.calls)
	return out
}

func TestClientForwardsExecutableAndArgs(t *testing.T) {
	t.Parallel()
	specs := []struct {
		name string
		run  func(*Client) error
		want []string
	}{
		{"list projects", func(c *Client) error { _, err := c.ListProjects(context.Background()); return err }, ListProjectsArgs()},
		{"list editors", func(c *Client) error { _, err := c.ListEditors(context.Background()); return err }, ListEditorsArgs()},
		{"list running", func(c *Client) error { _, err := c.ListRunningEditors(context.Background()); return err }, ListRunningEditorsArgs()},
		{"open", func(c *Client) error { return c.OpenProject(context.Background(), `C:\P`) }, OpenProjectArgs(`C:\P`)},
		{"pin", func(c *Client) error { return c.SetPinned(context.Background(), `C:\P`, true) }, SetPinnedArgs(`C:\P`, true)},
		{"unpin", func(c *Client) error { return c.SetPinned(context.Background(), `C:\P`, false) }, SetPinnedArgs(`C:\P`, false)},
		{"remove", func(c *Client) error { return c.RemoveProject(context.Background(), `C:\P`) }, RemoveProjectArgs(`C:\P`)},
		{"add", func(c *Client) error { return c.AddProject(context.Background(), `C:\P`) }, AddProjectArgs(`C:\P`)},
		{"close", func(c *Client) error { return c.CloseProject(context.Background(), `C:\P`) }, CloseProjectArgs(`C:\P`)},
	}
	for _, spec := range specs {
		spec := spec
		t.Run(spec.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeRunner{}
			client := NewClient("unity-bin", fake)
			if err := spec.run(client); err != nil {
				t.Fatalf("%s error = %v", spec.name, err)
			}
			calls := fake.snapshotCalls()
			if len(calls) != 1 {
				t.Fatalf("calls = %d, want 1", len(calls))
			}
			if calls[0].exe != "unity-bin" {
				t.Fatalf("exe = %q, want unity-bin", calls[0].exe)
			}
			if !reflect.DeepEqual(calls[0].args, spec.want) {
				t.Fatalf("args = %#v, want %#v", calls[0].args, spec.want)
			}
		})
	}
}

func TestNewClientNilRunner(t *testing.T) {
	t.Parallel()
	client := NewClient("unity", nil)
	if client.runner == nil {
		t.Fatal("NewClient(nil) runner = nil")
	}
	if _, ok := client.runner.(ExecRunner); !ok {
		t.Fatalf("runner type = %T, want ExecRunner", client.runner)
	}
}

func TestClientSetPinnedRejectsInvalidPaths(t *testing.T) {
	t.Parallel()
	invalid := []string{"", "   ", "/a/*", "/a/?", "/a/[0]", "/a/]", "/a/[", "/a/*/b", " * "}
	for _, path := range invalid {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			fake := &fakeRunner{}
			client := NewClient("unity", fake)
			err := client.SetPinned(context.Background(), path, true)
			requireCLIError(t, err, "INVALID_PATH", "")
			if calls := fake.snapshotCalls(); len(calls) != 0 {
				t.Fatalf("runner invoked %d times for invalid path %q", len(calls), path)
			}
		})
	}

	fake := &fakeRunner{}
	client := NewClient("unity", fake)
	valid := `C:\My Games\Proj (1)`
	if err := client.SetPinned(context.Background(), valid, true); err != nil {
		t.Fatalf("valid SetPinned error = %v", err)
	}
	calls := fake.snapshotCalls()
	if len(calls) != 1 || !reflect.DeepEqual(calls[0].args, SetPinnedArgs(valid, true)) {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestClientListFailures(t *testing.T) {
	t.Parallel()
	listMethods := []struct {
		name string
		call func(*Client) error
	}{
		{"projects", func(c *Client) error { _, err := c.ListProjects(context.Background()); return err }},
		{"editors", func(c *Client) error { _, err := c.ListEditors(context.Background()); return err }},
		{"running", func(c *Client) error { _, err := c.ListRunningEditors(context.Background()); return err }},
	}
	cases := []struct {
		name     string
		stdout   []byte
		stderr   []byte
		exitCode int
		wantCode string
		wantMsg  string
	}{
		{"blank nonzero stderr", nil, []byte("boom\n"), 2, "EXIT_2", "boom"},
		{"whitespace nonzero empty stderr", []byte("  \n\t"), []byte("  "), 3, "EXIT_3", "Unity CLI exited with code 3."},
		{"blank exit zero", nil, nil, 0, "EMPTY_OUTPUT", "Unity CLI returned empty output."},
		{"invalid nonblank json", []byte("{bad"), []byte("ignored"), 2, "INVALID_JSON", ""},
		{"envelope error", []byte(`{"success":false,"errors":[{"code":"HUB","message":"locked"}]}`), nil, 0, "HUB", "locked"},
	}
	for _, method := range listMethods {
		method := method
		for _, tc := range cases {
			tc := tc
			t.Run(method.name+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				fake := &fakeRunner{fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
					return tc.stdout, tc.stderr, tc.exitCode, nil
				}}
				client := NewClient("unity", fake)
				err := method.call(client)
				requireCLIError(t, err, tc.wantCode, tc.wantMsg)
			})
		}
	}

	t.Run("valid nonblank nonzero exit succeeds", func(t *testing.T) {
		t.Parallel()
		fake := &fakeRunner{fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
			return []byte(`{"success":true,"data":{"items":[]}}`), nil, 4, nil
		}}
		client := NewClient("unity", fake)
		projects, err := client.ListProjects(context.Background())
		if err != nil || len(projects) != 0 {
			t.Fatalf("ListProjects = %v, %v", projects, err)
		}
	})
}

func TestClientCommandFailures(t *testing.T) {
	t.Parallel()
	commandMethods := []struct {
		name string
		call func(*Client) error
	}{
		{"open", func(c *Client) error { return c.OpenProject(context.Background(), "/p") }},
		{"add", func(c *Client) error { return c.AddProject(context.Background(), "/p") }},
		{"close", func(c *Client) error { return c.CloseProject(context.Background(), "/p") }},
		{"pin", func(c *Client) error { return c.SetPinned(context.Background(), "/p", true) }},
	}
	cases := []struct {
		name     string
		stdout   []byte
		stderr   []byte
		exitCode int
		wantOK   bool
		wantCode string
		wantMsg  string
	}{
		{"blank nonzero stderr", nil, []byte(" bad \n"), 4, false, "EXIT_4", "bad"},
		{"blank nonzero default", nil, nil, 5, false, "EXIT_5", "Unity CLI exited with code 5."},
		{"success true nonzero exit", []byte(`{"success":true}`), nil, 9, true, "", ""},
		{"envelope error", []byte(`{"success":false,"errors":[{"code":"E","message":"M"}]}`), nil, 0, false, "E", "M"},
		{"invalid json exit zero", []byte("{bad"), nil, 0, true, "", ""},
		{"item failed", []byte(`{"success":true,"data":[{"ok":false,"error":"no"}]}`), nil, 0, false, "ITEM_FAILED", "no"},
	}
	for _, method := range commandMethods {
		method := method
		for _, tc := range cases {
			tc := tc
			t.Run(method.name+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				fake := &fakeRunner{fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
					return tc.stdout, tc.stderr, tc.exitCode, nil
				}}
				client := NewClient("unity", fake)
				err := method.call(client)
				if tc.wantOK {
					if err != nil {
						t.Fatalf("error = %v, want nil", err)
					}
					return
				}
				requireCLIError(t, err, tc.wantCode, tc.wantMsg)
			})
		}
	}

	t.Run("remove requires removed", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name     string
			stdout   string
			wantCode string
			wantMsg  string
		}{
			{"not removed", `{"success":true,"data":[{"removed":false}]}`, "NOT_REMOVED", "Project was not removed from Unity Hub."},
			{"empty array", `{"success":true,"data":[]}`, "NOT_REMOVED", "Unity CLI did not remove the project."},
		} {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				fake := &fakeRunner{fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
					return []byte(tc.stdout), nil, 0, nil
				}}
				err := NewClient("unity", fake).RemoveProject(context.Background(), "/p")
				requireCLIError(t, err, tc.wantCode, tc.wantMsg)
			})
		}
		fake := &fakeRunner{fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
			return []byte(`{"success":true,"data":[{"removed":true}]}`), nil, 0, nil
		}}
		if err := NewClient("unity", fake).RemoveProject(context.Background(), "/p"); err != nil {
			t.Fatalf("remove success error = %v", err)
		}
	})
}

func TestClientRunnerErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		fn       func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error)
		ctx      func() (context.Context, context.CancelFunc)
		wantCode string
		wantMsg  string
	}{
		{
			name: "returned canceled",
			fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
				return nil, nil, -1, context.Canceled
			},
			wantCode: "CANCELLED",
		},
		{
			name: "returned deadline",
			fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
				return nil, nil, -1, context.DeadlineExceeded
			},
			wantCode: "TIMEOUT",
		},
		{
			name: "spawn error",
			fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
				return nil, nil, -1, errors.New("spawn failed")
			},
			wantCode: "SPAWN_ERROR", wantMsg: "spawn failed",
		},
		{
			name: "context canceled",
			fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
				return nil, nil, -1, ctx.Err()
			},
			ctx: func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx, cancel
			},
			wantCode: "CANCELLED",
		},
		{
			name: "context deadline",
			fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
				return nil, nil, -1, ctx.Err()
			},
			ctx: func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				return ctx, cancel
			},
			wantCode: "TIMEOUT",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeRunner{fn: tc.fn}
			client := NewClient("unity", fake)
			ctx := context.Background()
			if tc.ctx != nil {
				var cancel context.CancelFunc
				ctx, cancel = tc.ctx()
				defer cancel()
			}
			projects, err := client.ListProjects(ctx)
			if projects != nil {
				t.Fatalf("projects = %#v, want nil", projects)
			}
			requireCLIError(t, err, tc.wantCode, tc.wantMsg)
			err = client.OpenProject(ctx, "/p")
			requireCLIError(t, err, tc.wantCode, tc.wantMsg)
		})
	}
}

func commandKey(args []string) string {
	if len(args) >= 2 {
		return args[0] + " " + args[1]
	}
	if len(args) == 1 {
		return args[0]
	}
	return ""
}

type barrierRunner struct {
	started   chan string
	release   chan struct{}
	responses map[string][]byte
}

func (r *barrierRunner) Run(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
	key := commandKey(args)
	r.started <- key
	<-r.release
	return r.responses[key], nil, 0, nil
}

func TestLoadRunsCallsConcurrently(t *testing.T) {
	t.Parallel()
	runner := &barrierRunner{
		started: make(chan string, 3),
		release: make(chan struct{}),
		responses: map[string][]byte{
			"projects --all":  []byte(`{"success":true,"data":{"items":[{"title":"P","path":"C:\\P","version":"6000.3.27f1"}]}}`),
			"editors -i":      []byte(`{"success":true,"data":{"items":[{"version":"6000.3.27f1"}]}}`),
			"editors running": []byte(`{"success":true,"data":{"items":[{"projectPath":"C:\\P","version":"6000.3.27f1","pid":42}]}}`),
		},
	}
	client := NewClient("unity", runner)
	done := make(chan Snapshot, 1)
	go func() {
		done <- Load(context.Background(), client)
	}()

	seen := make(map[string]bool)
	timeout := time.After(3 * time.Second)
	for len(seen) < 3 {
		select {
		case key := <-runner.started:
			seen[key] = true
		case <-timeout:
			close(runner.release)
			t.Fatalf("Load did not start all three list calls concurrently; started=%v", seen)
		}
	}
	close(runner.release)

	var snap Snapshot
	select {
	case snap = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Load did not finish after releasing calls")
	}
	for _, key := range []string{"projects --all", "editors -i", "editors running"} {
		if !seen[key] {
			t.Fatalf("missing concurrent call %q; seen=%v", key, seen)
		}
	}
	if snap.ProjectsErr != nil || snap.EditorsErr != nil || snap.RunningErr != nil {
		t.Fatalf("errors = %v %v %v", snap.ProjectsErr, snap.EditorsErr, snap.RunningErr)
	}
	if snap.LoadedAt.IsZero() {
		t.Fatal("LoadedAt is zero")
	}
	if len(snap.Projects) != 1 || !snap.Projects[0].Running || snap.Projects[0].RunningPID != 42 {
		t.Fatalf("projects = %+v", snap.Projects)
	}
	if !snap.Projects[0].EditorInstalled {
		t.Fatalf("project EditorInstalled = false, want true")
	}
	if len(snap.Editors) != 1 || !snap.Editors[0].Running {
		t.Fatalf("editors = %+v", snap.Editors)
	}
}

func TestLoadPartialFailureDoesNotCancelSiblings(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	seen := make(map[string]int)
	fake := &fakeRunner{fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
		key := commandKey(args)
		mu.Lock()
		seen[key]++
		mu.Unlock()
		switch key {
		case "projects --all":
			return nil, []byte("boom\n"), 2, nil
		case "editors -i":
			return []byte(`{"success":true,"data":{"items":[{"version":"6000.3.27f1"}]}}`), nil, 0, nil
		case "editors running":
			return []byte(`{"success":true,"data":{"items":[{"projectPath":"/p","version":"6000.3.27f1","pid":7}]}}`), nil, 0, nil
		default:
			t.Errorf("unexpected call %q", key)
			return nil, nil, 1, nil
		}
	}}
	snap := Load(context.Background(), NewClient("unity", fake))
	requireCLIError(t, snap.ProjectsErr, "EXIT_2", "boom")
	if snap.EditorsErr != nil || snap.RunningErr != nil {
		t.Fatalf("editors/running errors = %v %v", snap.EditorsErr, snap.RunningErr)
	}
	if snap.ProjectsLoaded() || !snap.EditorsLoaded() || !snap.RunningLoaded() {
		t.Fatalf("loaded flags = projects %v editors %v running %v",
			snap.ProjectsLoaded(), snap.EditorsLoaded(), snap.RunningLoaded())
	}
	if len(snap.Projects) != 0 || len(snap.Editors) != 1 || len(snap.Running) != 1 {
		t.Fatalf("snapshot lists = %+v", snap)
	}
	if !snap.Editors[0].Running {
		t.Fatal("editor Running = false, want true after Correlate")
	}
	mu.Lock()
	defer mu.Unlock()
	for _, key := range []string{"projects --all", "editors -i", "editors running"} {
		if seen[key] != 1 {
			t.Fatalf("call %q count = %d, want 1 (seen=%v)", key, seen[key], seen)
		}
	}
}

func TestLoadAllFailures(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	fake := &fakeRunner{fn: func(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
		return nil, nil, -1, boom
	}}
	snap := Load(context.Background(), NewClient("unity", fake))
	requireCLIError(t, snap.ProjectsErr, "SPAWN_ERROR", "boom")
	requireCLIError(t, snap.EditorsErr, "SPAWN_ERROR", "boom")
	requireCLIError(t, snap.RunningErr, "SPAWN_ERROR", "boom")
	if snap.ProjectsLoaded() || snap.EditorsLoaded() || snap.RunningLoaded() {
		t.Fatal("loaded flags should be false on errors")
	}
	if snap.LoadedAt.IsZero() {
		t.Fatal("LoadedAt is zero")
	}
}

// A CLI that hangs must not keep the app busy for ever.
func TestEveryCommandHasADeadline(t *testing.T) {
	r := runnerFunc(func(ctx context.Context, _ string, _ []string) ([]byte, []byte, int, error) {
		at, ok := ctx.Deadline()
		if left := time.Until(at); !ok || left > commandTimeout || left < commandTimeout-10*time.Second {
			t.Errorf("deadline %v, %v", at, ok)
		}
		return nil, nil, -1, context.DeadlineExceeded
	})
	_, err := NewClient("unity", r).ListProjects(context.Background())
	requireCLIError(t, err, "TIMEOUT", "Unity CLI command timed out.")
}

type runnerFunc func(context.Context, string, []string) ([]byte, []byte, int, error)

func (f runnerFunc) Run(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
	return f(ctx, exe, args)
}
