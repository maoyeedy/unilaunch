// Command unilaunch is a terminal project launcher for Unity projects.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	ghterm "github.com/charmbracelet/x/term"

	"github.com/maoyeedy/unilaunch/internal/cli"
	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/text"
	"github.com/maoyeedy/unilaunch/internal/tui"
	"github.com/maoyeedy/unilaunch/internal/window"
)

const redirectedMessage = "Error: unilaunch interactive TUI requires a terminal (stdin and stdout must not be redirected).\nUse --no-tui for plain output or --json for structured JSON.\n"

type deps struct {
	lookPath   func() string
	newRunner  func() core.Runner
	stdinTTY   func(io.Reader) bool
	stdoutTTY  func(io.Writer) bool
	runTUI     func(ctx context.Context, client *core.Client, snap core.Snapshot) error
	pick       func(ctx context.Context, w io.Writer, snap core.Snapshot, query string) (core.Project, bool, error)
	openURL    func(url string) error
	focus      func(pid int) error
	preloadCtx func(parent context.Context) (context.Context, func())
}

func defaultDeps() deps {
	return deps{
		lookPath:  core.LookPath,
		newRunner: func() core.Runner { return core.ExecRunner{} },
		stdinTTY: func(r io.Reader) bool {
			f, ok := r.(*os.File)
			return ok && ghterm.IsTerminal(f.Fd())
		},
		stdoutTTY: func(w io.Writer) bool {
			f, ok := w.(*os.File)
			return ok && ghterm.IsTerminal(f.Fd())
		},
		runTUI:  tui.Run,
		pick:    tui.Pick,
		openURL: func(url string) error { return tui.OpenPath(url, false) },
		focus:   window.Focus,
		preloadCtx: func(parent context.Context) (context.Context, func()) {
			return signal.NotifyContext(parent, os.Interrupt)
		},
	}
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr, defaultDeps()))
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, d deps) int {
	opts, err := cli.Parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n%s", err, cli.Usage)
		return 1
	}
	switch opts.Mode {
	case cli.ModeHelp:
		fmt.Fprint(stdout, cli.Usage)
		return 0
	case cli.ModeVersion:
		fmt.Fprintln(stdout, cli.VersionLine())
		return 0
	}

	exe := d.lookPath()
	if exe == "" {
		msg := core.MissingCLIHelp
		if !strings.HasSuffix(msg, "\n") {
			msg += "\n"
		}
		fmt.Fprint(stderr, msg)
		return 1
	}
	client := core.NewClient(exe, d.newRunner())

	switch opts.Mode {
	case cli.ModePlain, cli.ModeJSON:
		projects, err := client.ListProjects(ctx)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		projects = core.Filter(projects, opts.Query)
		core.Sort(projects)
		if opts.Mode == cli.ModePlain {
			fmt.Fprint(stdout, core.FormatPlain(projects))
			return 0
		}
		data, err := core.FormatJSON(projects)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		stdout.Write(data)
		stdout.Write([]byte("\n"))
		return 0
	}

	if opts.Query == "" && (!d.stdinTTY(stdin) || !d.stdoutTTY(stdout)) {
		fmt.Fprint(stderr, redirectedMessage)
		return 1
	}
	preloadCtx, stop := d.preloadCtx(ctx)
	snap := core.Load(preloadCtx, client)
	canceled := preloadCtx.Err() != nil
	stop()
	if canceled {
		return 130
	}
	if opts.Query != "" {
		return launchByName(ctx, client, snap, opts.Query, stdin, stdout, stderr, d)
	}
	if err := d.runTUI(ctx, client, snap); err != nil {
		if errors.Is(err, context.Canceled) {
			return 130
		}
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

// launchByName opens the project that name stands for. It asks when there are
// several, on stderr so that stdout has the outcome only.
func launchByName(ctx context.Context, client *core.Client, snap core.Snapshot, name string, stdin io.Reader, stdout, stderr io.Writer, d deps) int {
	if snap.ProjectsErr != nil {
		fmt.Fprintf(stderr, "Error: %v\n", snap.ProjectsErr)
		return 1
	}
	p, ok := core.Pick(snap.Projects, name)
	if !ok {
		matches := core.Filter(snap.Projects, name)
		core.SortBy(matches, core.SortTitle, false)
		if len(matches) == 0 {
			fmt.Fprintf(stderr, "Error: no project named %q\n", name)
			return 1
		}
		if !d.stdinTTY(stdin) || !d.stdoutTTY(stderr) {
			fmt.Fprintf(stderr, "Error: %q is not the full name of one project; matching projects:\n", name)
			for _, mp := range matches {
				fmt.Fprintf(stderr, "  %s\n", text.Sanitize(mp.DisplayTitle()))
			}
			fmt.Fprint(stderr, "Run unilaunch with the full name to launch.\n")
			return 1
		}
		var err error
		if p, ok, err = d.pick(ctx, stderr, snap, name); err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		if !ok {
			return 130
		}
	}
	return open(ctx, client, snap, p, stdout, stderr, d)
}

// open launches a project, or switches to it when it is open already. A
// project that cannot be launched is a failure, even when Hub can help.
func open(ctx context.Context, client *core.Client, snap core.Snapshot, p core.Project, stdout, stderr io.Writer, d deps) int {
	title, version := text.Sanitize(p.DisplayTitle()), text.Sanitize(p.Version)
	done := "Launched " + title
	if version != "" {
		done += " (" + version + ")"
	}
	var err error
	switch {
	case p.Missing:
		fmt.Fprintf(stderr, "Error: the folder of %s was not found: %s\n", title, text.Sanitize(p.Path))
		return 1
	case p.Running:
		done = "Switched to " + title
		err = d.focus(p.RunningPID)
	case snap.EditorMissing(p):
		fmt.Fprintf(stderr, "Error: %s needs Unity %s, which is not installed\n", title, version)
		if url := p.InstallURL(); url != "" && d.openURL(url) == nil {
			fmt.Fprintln(stderr, "Opened Unity Hub to install it.")
		}
		return 1
	default:
		err = client.OpenProject(ctx, p.Path)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Error: could not open %s: %v\n", title, err)
		return 1
	}
	fmt.Fprintln(stdout, done)
	return 0
}
