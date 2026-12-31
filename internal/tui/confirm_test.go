package tui

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/maoyeedy/unilaunch/internal/core"
)

func TestConfirmLaunch(t *testing.T) {
	p := core.Project{Title: "unity", Path: "E:/" + "thesis" + "/workspaces/unity", Version: "6000.3.27f1"}
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{"y", true}, {"Y", true}, {"\r", false}, {"\n", false},
		{"n", false}, {"\x1b", false}, {"", false},
		{"\x1b[Iy", true}, {"\x1b[IO", false}, {"\x1b[Ay", true}, {"\x1b[\r", false},
	} {
		var out bytes.Buffer
		got, err := ConfirmLaunch(context.Background(), strings.NewReader(tc.in), &out, p)
		if err != nil || got != tc.want {
			t.Fatalf("ConfirmLaunch(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
		s := out.String()
		if !strings.Contains(s, "E:/thesis/workspaces/unity") || !strings.Contains(s, "6000.3.27f1") {
			t.Fatalf("prompt missing path or version: %q", s)
		}
	}
}
