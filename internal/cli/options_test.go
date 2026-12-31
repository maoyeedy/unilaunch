package cli

import (
	"strings"
	"testing"
)

func TestParseModes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		want Mode
	}{
		{"default tui", nil, ModeTUI},
		{"help long", []string{"--help"}, ModeHelp},
		{"help short", []string{"-h"}, ModeHelp},
		{"version long", []string{"--version"}, ModeVersion},
		{"version short", []string{"-v"}, ModeVersion},
		{"plain", []string{"--no-tui"}, ModePlain},
		{"json", []string{"--json"}, ModeJSON},
		{"last wins plain json", []string{"--no-tui", "--json"}, ModeJSON},
		{"last wins json plain", []string{"--json", "--no-tui"}, ModePlain},
		{"help terminal", []string{"--help", "--bogus"}, ModeHelp},
		{"version terminal", []string{"--version", "--no-tui"}, ModeVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Parse(tt.args)
			if err != nil {
				t.Fatalf("Parse(%v) error = %v", tt.args, err)
			}
			if got.Mode != tt.want {
				t.Fatalf("Parse(%v).Mode = %v, want %v", tt.args, got.Mode, tt.want)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()
	for _, arg := range []string{"--bogus", "-x", "--theme=latte", "--no-tui=false"} {
		t.Run(arg, func(t *testing.T) {
			t.Parallel()
			if _, err := Parse([]string{arg}); err == nil {
				t.Fatalf("Parse(%q) error = nil, want error", arg)
			}
		})
	}
	if _, err := Parse([]string{"--bogus", "--help"}); err == nil {
		t.Fatal("first error should win before --help")
	}
}

func TestVersionLine(t *testing.T) {
	prev := Version
	t.Cleanup(func() { Version = prev })

	Version = "v1.2.3"
	if got, want := VersionLine(), "unilaunch 1.2.3"; got != want {
		t.Fatalf("VersionLine() = %q, want %q", got, want)
	}

	Version = ""
	if got := VersionLine(); !strings.HasPrefix(got, "unilaunch ") || got == "unilaunch " {
		t.Fatalf("VersionLine() without Version = %q, want unilaunch <version>", got)
	}
}
