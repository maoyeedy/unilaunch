package core

import (
	"errors"
	"strings"
	"testing"
)

func requireCLIError(t *testing.T, err error, code, wantMsg string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want [%s] %s", code, wantMsg)
	}
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error %T %v is not *CLIError", err, err)
	}
	if cliErr.Code != code {
		t.Fatalf("error code = %q, want %q (message %q)", cliErr.Code, code, cliErr.Message)
	}
	if wantMsg != "" && cliErr.Message != wantMsg {
		t.Fatalf("error message = %q, want %q", cliErr.Message, wantMsg)
	}
}

func TestParseProjectsValid(t *testing.T) {
	t.Parallel()
	stdout := []byte(`{
	  "success": true,
	  "command": "projects --all",
	  "data": {
	    "items": [
	      {
	        "title": "MyGame",
	        "path": "C:\\Projects\\MyGame",
	        "version": "6000.3.27f1",
	        "architecture": "x86_64",
	        "changeset": "672d562a42a7",
	        "lastModified": 1798356811234,
	        "isFavorite": true,
	        "missing": false,
	        "renderPipeline": "URP",
	        "buildTarget": "StandaloneWindows64",
	        "vcsProvider": "git",
	        "organizationName": "acme",
	        "repositoryName": "my-game",
	        "projectPathInsideRepository": "Unity",
	        "unknownFutureField": { "nested": true }
	      },
	      {
	        "title": "OldMissing",
	        "path": "C:\\Projects\\OldMissing",
	        "version": "6000.0.1f1",
	        "lastModified": null,
	        "isFavorite": false,
	        "missing": true
	      },
	      null,
	      {
	        "path": "D:/Work/NoTitle/",
	        "lastModified": 0
	      }
	    ],
	    "total": 4,
	    "nextPage": null,
	    "partial": false
	  },
	  "errors": [],
	  "warnings": []
	}`)
	projects, err := ParseProjects(stdout)
	if err != nil {
		t.Fatalf("ParseProjects error = %v", err)
	}
	if len(projects) != 3 {
		t.Fatalf("len(projects) = %d, want 3", len(projects))
	}
	first := projects[0]
	if first.Title != "MyGame" || first.Path != `C:\Projects\MyGame` || first.Version != "6000.3.27f1" {
		t.Fatalf("first basic fields = %+v", first)
	}
	if first.Architecture != "x86_64" || first.Changeset != "672d562a42a7" || first.VcsProvider != "git" {
		t.Fatalf("first metadata fields = %+v", first)
	}
	if first.LastModified == nil || *first.LastModified != 1798356811234 {
		t.Fatalf("first LastModified = %v", first.LastModified)
	}
	if !first.IsFavorite || first.Missing {
		t.Fatalf("first flags = favorite %v missing %v", first.IsFavorite, first.Missing)
	}
	if first.RenderPipeline != "URP" || first.BuildTarget != "StandaloneWindows64" {
		t.Fatalf("first pipeline/target = %+v", first)
	}
	if first.OrganizationName != "acme" || first.RepositoryName != "my-game" || first.ProjectPathInsideRepository != "Unity" {
		t.Fatalf("first repo fields = %+v", first)
	}
	if first.DisplayTitle() != "MyGame" {
		t.Fatalf("first DisplayTitle() = %q", first.DisplayTitle())
	}

	second := projects[1]
	if second.LastModified != nil || !second.Missing || second.IsFavorite {
		t.Fatalf("second = %+v", second)
	}
	if second.Changeset != "" || second.RenderPipeline != "" || second.VcsProvider != "" || second.BuildTarget != "" {
		t.Fatalf("second defaults = %+v", second)
	}
	if second.DisplayTitle() != "OldMissing" {
		t.Fatalf("second DisplayTitle() = %q", second.DisplayTitle())
	}

	third := projects[2]
	if third.Title != "" || third.LastModified == nil || *third.LastModified != 0 {
		t.Fatalf("third = %+v", third)
	}
	if third.DisplayTitle() != "NoTitle" {
		t.Fatalf("third DisplayTitle() = %q, want NoTitle", third.DisplayTitle())
	}
}

func TestParseProjectsTolerance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		json string
	}{
		{"data missing", `{"success":true}`},
		{"data null", `{"success":true,"data":null}`},
		{"items missing", `{"success":true,"data":{"total":0}}`},
		{"items null", `{"success":true,"data":{"items":null}}`},
		{"null items dropped", `{"success":true,"data":{"items":[null]}}`},
		{"empty items", `{"success":true,"data":{"items":[]}}`},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			projects, err := ParseProjects([]byte(tt.json))
			if err != nil {
				t.Fatalf("ParseProjects error = %v", err)
			}
			if projects == nil {
				t.Fatal("projects = nil, want non-nil empty slice")
			}
			if len(projects) != 0 {
				t.Fatalf("len(projects) = %d, want 0", len(projects))
			}
		})
	}

	t.Run("case-insensitive keys", func(t *testing.T) {
		t.Parallel()
		projects, err := ParseProjects([]byte(`{"SUCCESS":true,"DATA":{"ITEMS":[{"TITLE":"Up","PATH":"/p","LASTMODIFIED":5}]}}`))
		if err != nil {
			t.Fatalf("ParseProjects error = %v", err)
		}
		if len(projects) != 1 || projects[0].Title != "Up" || projects[0].Path != "/p" {
			t.Fatalf("projects = %+v", projects)
		}
		if projects[0].LastModified == nil || *projects[0].LastModified != 5 {
			t.Fatalf("LastModified = %v", projects[0].LastModified)
		}
	})
}

func TestParseProjectsErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		code    string
		message string
	}{
		{"empty", "", "EMPTY_OUTPUT", "Unity CLI returned empty output."},
		{"whitespace", " \n\t ", "EMPTY_OUTPUT", "Unity CLI returned empty output."},
		{"malformed", "{not json", "INVALID_JSON", ""},
		{"null", "null", "INVALID_JSON", "Unity CLI returned null JSON."},
		{"array", "[]", "INVALID_JSON", ""},
		{"error envelope", `{"success":false,"data":null,"errors":[{"code":"HUB_LOCKED","message":"Database is busy"}],"warnings":[]}`, "HUB_LOCKED", "Database is busy"},
		{"error defaults", `{"success":false}`, "CLI_ERROR", "Unity CLI command failed."},
		{"error blank first", `{"success":false,"errors":[{"code":"  ","message":"  "}]}`, "CLI_ERROR", "Unity CLI command failed."},
		{"error partial code", `{"success":false,"errors":[{"code":"X","message":""}]}`, "X", "Unity CLI command failed."},
		{"error partial message", `{"success":false,"errors":[{"code":"","message":"bad"}]}`, "CLI_ERROR", "bad"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseProjects([]byte(tt.in))
			requireCLIError(t, err, tt.code, tt.message)
			if tt.code == "INVALID_JSON" && tt.message == "" && !strings.HasPrefix(err.Error(), "[INVALID_JSON] Failed to parse Unity CLI JSON: ") {
				t.Fatalf("error = %q, want parse prefix", err.Error())
			}
		})
	}
}

func TestParseEditors(t *testing.T) {
	t.Parallel()
	stdout := []byte(`{
	  "success": true,
	  "data": {
	    "items": [
	      {
	        "version": "6000.3.27f1",
	        "alias": "Unity 6",
	        "architecture": "x86_64",
	        "installed": true,
	        "location": "C:\\Program Files\\Unity",
	        "modules": "core,ugui",
	        "moduleNames": ["core", "ugui"],
	        "default": true,
	        "unknown": 1
	      },
	      {"version": "2022.3.1f1", "moduleNames": null},
	      null,
	      {"version": "2021.1.1f1"}
	    ],
	    "total": 4
	  },
	  "errors": []
	}`)
	editors, err := ParseEditors(stdout)
	if err != nil {
		t.Fatalf("ParseEditors error = %v", err)
	}
	if len(editors) != 3 {
		t.Fatalf("len(editors) = %d, want 3", len(editors))
	}
	first := editors[0]
	if first.Version != "6000.3.27f1" || first.Alias != "Unity 6" || first.Architecture != "x86_64" {
		t.Fatalf("first = %+v", first)
	}
	if !first.Installed || !first.IsDefault {
		t.Fatalf("first flags installed=%v default=%v", first.Installed, first.IsDefault)
	}
	if first.Location != `C:\Program Files\Unity` || first.Modules != "core,ugui" {
		t.Fatalf("first location/modules = %+v", first)
	}
	if len(first.ModuleNames) != 2 || first.ModuleNames[0] != "core" || first.ModuleNames[1] != "ugui" {
		t.Fatalf("first ModuleNames = %#v", first.ModuleNames)
	}
	if editors[1].ModuleNames == nil || len(editors[1].ModuleNames) != 0 {
		t.Fatalf("second ModuleNames = %#v, want non-nil empty", editors[1].ModuleNames)
	}
	if editors[2].ModuleNames == nil || len(editors[2].ModuleNames) != 0 {
		t.Fatalf("third ModuleNames = %#v, want non-nil empty", editors[2].ModuleNames)
	}
	if editors[1].IsDefault || editors[2].Installed {
		t.Fatalf("default flags leaked: %+v", editors)
	}
}

func TestParseEditorsToleranceAndErrors(t *testing.T) {
	t.Parallel()
	for _, in := range []string{`{"success":true}`, `{"success":true,"data":null}`, `{"success":true,"data":{"items":null}}`} {
		editors, err := ParseEditors([]byte(in))
		if err != nil || editors == nil || len(editors) != 0 {
			t.Fatalf("ParseEditors(%s) = %#v, %v", in, editors, err)
		}
	}
	_, err := ParseEditors([]byte(`{"success":false,"errors":[]}`))
	requireCLIError(t, err, "CLI_ERROR", "Unity CLI editors command failed.")
	_, err = ParseEditors([]byte(`{"success":false,"errors":[{"code":"E","message":"bad"}]}`))
	requireCLIError(t, err, "E", "bad")
	_, err = ParseEditors(nil)
	requireCLIError(t, err, "EMPTY_OUTPUT", "Unity CLI returned empty output.")
	_, err = ParseEditors([]byte("null"))
	requireCLIError(t, err, "INVALID_JSON", "Unity CLI returned null JSON.")
	_, err = ParseEditors([]byte("{bad"))
	if err == nil || !strings.HasPrefix(err.Error(), "[INVALID_JSON] Failed to parse editors JSON: ") {
		t.Fatalf("ParseEditors bad JSON error = %v", err)
	}
}

func TestParseRunningEditorsArrays(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		json string
		want []string
	}{
		{"items preferred", `{"success":true,"data":{"items":[{"projectPath":"/items"}],"instances":[{"projectPath":"/instances"}]}}`, []string{"/items"}},
		{"instances fallback", `{"success":true,"data":{"instances":[{"projectPath":"/instances"}]}}`, []string{"/instances"}},
		{"items null falls back", `{"success":true,"data":{"items":null,"instances":[{"projectPath":"/instances"}]}}`, []string{"/instances"}},
		{"items nonarray falls back", `{"success":true,"data":{"items":{},"instances":[{"projectPath":"/instances"}]}}`, []string{"/instances"}},
		{"items empty wins", `{"success":true,"data":{"items":[],"instances":[{"projectPath":"/instances"}]}}`, nil},
		{"no arrays", `{"success":true,"data":{"count":2,"instances":null}}`, nil},
		{"data missing", `{"success":true}`, nil},
		{"data null", `{"success":true,"data":null}`, nil},
		{"data array", `{"success":true,"data":[]}`, nil},
		{"data string", `{"success":true,"data":"x"}`, nil},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseRunningEditors([]byte(tt.json))
			if err != nil {
				t.Fatalf("ParseRunningEditors error = %v", err)
			}
			if got == nil {
				t.Fatal("result = nil, want non-nil")
			}
			if len(got) != len(tt.want) {
				t.Fatalf("len = %d, want %d (%+v)", len(got), len(tt.want), got)
			}
			for i, path := range tt.want {
				if got[i].ProjectPath != path {
					t.Fatalf("got[%d].ProjectPath = %q, want %q", i, got[i].ProjectPath, path)
				}
			}
		})
	}
}

func TestParseRunningEditorsItems(t *testing.T) {
	t.Parallel()
	stdout := []byte(`{
	  "success": true,
	  "data": {
	    "count": 9,
	    "instances": [{"projectPath":"/ignored"}],
	    "items": [
	      {"projectPath":"/a","project":"/b","path":"/c","version":"6000.3.27f1","state":"running","pid":1234,"extra":true},
	      {"project":"/p2","path":"/c2","pid":3000000000},
	      {"path":"/p3","pid":"55"},
	      "str", null, 42, [],
	      {"projectPath":"","project":"/ignored-empty"},
	      {"projectPath":123,"project":"/fallback","pid":1.5},
	      {"version":"1","state":"idle"},
	      {"path":"/neg","pid":-5},
	      {"path":"/zero","pid":0}
	    ]
	  }
	}`)
	got, err := ParseRunningEditors(stdout)
	if err != nil {
		t.Fatalf("ParseRunningEditors error = %v", err)
	}
	if len(got) != 8 {
		t.Fatalf("len = %d, want 8: %+v", len(got), got)
	}
	if got[0].ProjectPath != "/a" || got[0].Version != "6000.3.27f1" || got[0].State != "running" || got[0].PID == nil || *got[0].PID != 1234 {
		t.Fatalf("item 0 = %+v", got[0])
	}
	if got[1].ProjectPath != "/p2" || got[1].PID != nil {
		t.Fatalf("item 1 = %+v", got[1])
	}
	if got[2].ProjectPath != "/p3" || got[2].PID != nil {
		t.Fatalf("item 2 = %+v", got[2])
	}
	if got[3].ProjectPath != "" || got[3].Version != "" || got[3].State != "" || got[3].PID != nil {
		t.Fatalf("item 3 = %+v", got[3])
	}
	if got[4].ProjectPath != "/fallback" || got[4].PID != nil {
		t.Fatalf("item 4 = %+v", got[4])
	}
	if got[5].ProjectPath != "" || got[5].Version != "1" || got[5].State != "idle" {
		t.Fatalf("item 5 = %+v", got[5])
	}
	if got[6].ProjectPath != "/neg" || got[6].PID == nil || *got[6].PID != -5 {
		t.Fatalf("item 6 = %+v", got[6])
	}
	if got[7].ProjectPath != "/zero" || got[7].PID == nil || *got[7].PID != 0 {
		t.Fatalf("item 7 = %+v", got[7])
	}
}

func TestParseRunningEditorsErrors(t *testing.T) {
	t.Parallel()
	_, err := ParseRunningEditors([]byte(`{"success":false,"errors":[]}`))
	requireCLIError(t, err, "CLI_ERROR", "Unity CLI running editors command failed.")
	_, err = ParseRunningEditors(nil)
	requireCLIError(t, err, "EMPTY_OUTPUT", "Unity CLI returned empty output.")
	_, err = ParseRunningEditors([]byte("null"))
	requireCLIError(t, err, "INVALID_JSON", "Unity CLI returned null JSON.")
	_, err = ParseRunningEditors([]byte("{bad"))
	if err == nil || !strings.HasPrefix(err.Error(), "[INVALID_JSON] Failed to parse running editors JSON: ") {
		t.Fatalf("ParseRunningEditors bad JSON error = %v", err)
	}
}

func TestParseCommandResult(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		stdout        string
		stderr        string
		exitCode      int
		requireRemove bool
		wantOK        bool
		wantCode      string
		wantMessage   string
	}{
		{
			name:          "remove ok",
			stdout:        `{"success":true,"data":[{"path":"p","ok":true,"removed":true}],"errors":[]}`,
			requireRemove: true,
			wantOK:        true,
		},
		{
			name:     "ok false with error",
			stdout:   `{"success":true,"data":[{"path":"p","ok":false,"removed":false,"error":"Locked"}],"errors":[]}`,
			wantCode: "ITEM_FAILED", wantMessage: "Locked",
		},
		{
			name:     "ok false with message",
			stdout:   `{"success":true,"data":[{"ok":false,"message":"Nope"}]}`,
			wantCode: "ITEM_FAILED", wantMessage: "Nope",
		},
		{
			name:     "ok false error blank falls to message",
			stdout:   `{"success":true,"data":[{"ok":false,"error":"  ","message":"Msg"}]}`,
			wantCode: "ITEM_FAILED", wantMessage: "Msg",
		},
		{
			name:     "ok false no message",
			stdout:   `{"success":true,"data":[{"ok":false}]}`,
			wantCode: "ITEM_FAILED", wantMessage: "Unity CLI operation failed.",
		},
		{
			name:     "ok false nonstring error",
			stdout:   `{"success":true,"data":[{"ok":false,"error":123}]}`,
			wantCode: "ITEM_FAILED", wantMessage: "Unity CLI operation failed.",
		},
		{
			name:          "removed false",
			stdout:        `{"success":true,"data":[{"path":"p","ok":true,"removed":false}]}`,
			requireRemove: true,
			wantCode:      "NOT_REMOVED", wantMessage: "Project was not removed from Unity Hub.",
		},
		{
			name:          "removed false with error",
			stdout:        `{"success":true,"data":[{"ok":true,"removed":false,"error":"Denied"}]}`,
			requireRemove: true,
			wantCode:      "NOT_REMOVED", wantMessage: "Denied",
		},
		{
			name:          "removed false with message",
			stdout:        `{"success":true,"data":[{"ok":true,"removed":false,"message":"Still there"}]}`,
			requireRemove: true,
			wantCode:      "NOT_REMOVED", wantMessage: "Still there",
		},
		{
			name:          "removed false default message",
			stdout:        `{"success":true,"data":[{"removed":false}]}`,
			requireRemove: true,
			wantCode:      "NOT_REMOVED", wantMessage: "Project was not removed from Unity Hub.",
		},
		{
			name:   "removed false ignored without require",
			stdout: `{"success":true,"data":[{"ok":true,"removed":false}]}`,
			wantOK: true,
		},
		{
			name:          "empty array require removed",
			stdout:        `{"success":true,"data":[],"errors":[]}`,
			requireRemove: true,
			wantCode:      "NOT_REMOVED", wantMessage: "Unity CLI did not remove the project.",
		},
		{
			name:   "empty array no require",
			stdout: `{"success":true,"data":[],"errors":[]}`,
			wantOK: true,
		},
		{
			name:     "error envelope",
			stdout:   `{"success":false,"data":null,"errors":[{"code":"NOT_FOUND","message":"Missing"}]}`,
			wantCode: "NOT_FOUND", wantMessage: "Missing",
		},
		{
			name:     "error envelope defaults",
			stdout:   `{"success":false}`,
			wantCode: "CLI_ERROR", wantMessage: "Unity CLI command failed.",
		},
		{
			name:          "data null require removed",
			stdout:        `{"success":true,"data":null}`,
			requireRemove: true,
			wantOK:        true,
		},
		{
			name:          "data object require removed",
			stdout:        `{"success":true,"data":{}}`,
			requireRemove: true,
			wantOK:        true,
		},
		{
			name:          "data missing require removed",
			stdout:        `{"success":true}`,
			requireRemove: true,
			wantOK:        true,
		},
		{
			name:     "ok false without require",
			stdout:   `{"success":true,"data":[{"ok":false}]}`,
			wantCode: "ITEM_FAILED", wantMessage: "Unity CLI operation failed.",
		},
		{
			name:          "nonobject array items skipped",
			stdout:        `{"success":true,"data":[null,5,"x",[1]]}`,
			requireRemove: true,
			wantOK:        true,
		},
		{
			name:          "exact lowercase keys only",
			stdout:        `{"success":true,"data":[{"OK":false,"REMOVED":false}]}`,
			requireRemove: true,
			wantOK:        true,
		},
		{
			name:   "invalid json exit zero",
			stdout: "{bad", wantOK: true,
		},
		{
			name: "invalid json exit five", stdout: "{bad", stderr: "boom\n", exitCode: 5,
			wantCode: "EXIT_5", wantMessage: "boom",
		},
		{
			name: "invalid json blank stderr", stdout: "{bad", stderr: " \n", exitCode: 5,
			wantCode: "EXIT_5", wantMessage: "Unity CLI exited with code 5.",
		},
		{
			name:   "blank stdout exit zero",
			wantOK: true,
		},
		{
			name: "blank stdout nonzero stderr", stderr: "bad", exitCode: 5,
			wantCode: "EXIT_5", wantMessage: "bad",
		},
		{
			name:   "null stdout nonzero",
			stdout: "null", stderr: "x", exitCode: 5,
			wantCode: "EXIT_5", wantMessage: "x",
		},
		{
			name:   "success true nonzero exit",
			stdout: `{"success":true}`, exitCode: 5, wantOK: true,
		},
		{
			name:   "success false nonzero exit",
			stdout: `{"success":false,"errors":[{"code":"E","message":"M"}]}`, exitCode: 5,
			wantCode: "E", wantMessage: "M",
		},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ParseCommandResult([]byte(tt.stdout), []byte(tt.stderr), tt.exitCode, tt.requireRemove)
			if tt.wantOK {
				if err != nil {
					t.Fatalf("error = %v, want nil", err)
				}
				return
			}
			requireCLIError(t, err, tt.wantCode, tt.wantMessage)
		})
	}
}
