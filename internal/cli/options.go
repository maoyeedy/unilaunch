// Package cli parses unilaunch command-line options.
package cli

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// Version is the user-visible unilaunch version without the leading "v".
// Release builds set it with -ldflags "-X github.com/maoyeedy/unilaunch/internal/cli.Version=<version>".
// When it is empty, VersionLine falls back to the module version recorded in the
// binary (go install) and then to "dev" for source builds.
var Version = ""

// Mode is the top-level action selected on the command line.
type Mode int

const (
	// ModeTUI starts the interactive terminal interface.
	ModeTUI Mode = iota
	// ModeHelp prints usage text.
	ModeHelp
	// ModeVersion prints the version.
	ModeVersion
	// ModePlain prints one plain-text line per project.
	ModePlain
	// ModeJSON prints the project list as a JSON array.
	ModeJSON
)

// Options is the parsed command-line configuration.
type Options struct {
	Mode Mode
	// Query is what to launch or list: the words that are not options.
	Query string
}

// Usage is the exact help text printed for --help and option errors.
const Usage = `unilaunch - terminal project launcher for Unity

Usage:
  unilaunch                       Show all projects, full screen
  unilaunch <name>                Launch the project with this exact name
                                  (case-insensitive); press y to confirm
                                  after seeing its full path. Otherwise shows a name-filtered
                                  list to pick from (title search only)
  unilaunch --no-tui              Print the projects as plain text
  unilaunch --json                Print the projects as JSON
  unilaunch --version             Print version
  unilaunch --help                Show this help

--no-tui and --json take a <name> too.
`

// Parse scans arguments left to right. The first terminal flag or error wins.
func Parse(args []string) (Options, error) {
	opts := Options{Mode: ModeTUI}
	var words []string
	for _, arg := range args {
		switch arg {
		case "--help", "-h":
			opts.Mode = ModeHelp
			return opts, nil
		case "--version", "-v":
			opts.Mode = ModeVersion
			return opts, nil
		case "--no-tui":
			opts.Mode = ModePlain
		case "--json":
			opts.Mode = ModeJSON
		default:
			if !strings.HasPrefix(arg, "-") {
				words = append(words, arg)
				continue
			}
			return Options{}, fmt.Errorf("Unknown option: %s", arg)
		}
	}
	opts.Query = strings.TrimSpace(strings.Join(words, " "))
	return opts, nil
}

// VersionLine returns the output of --version.
func VersionLine() string {
	return "unilaunch " + resolvedVersion()
}

// resolvedVersion returns Version when set, else the version Go recorded for
// the main module (set by go install module@version), else "dev".
func resolvedVersion() string {
	if v := strings.TrimSpace(Version); v != "" {
		return strings.TrimPrefix(v, "v")
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := strings.TrimSpace(info.Main.Version); v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v")
		}
	}
	return "dev"
}
