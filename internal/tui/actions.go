package tui

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/maoyeedy/unilaunch/internal/core"
)

// doneMsg reports the end of an action.
type doneMsg struct {
	err      error
	failure  string // what could not be done
	done     string // notice on success; empty when the screen shows it anyway
	selected string // project to select after the reload
	reload   bool
	launched string // path of the project that was launched
}

// start runs one action in the background. Only one runs at a time.
func (m *Model) start(working string, run func(context.Context) error, done doneMsg) tea.Cmd {
	if m.working != "" {
		return nil
	}
	m.working, m.notice = working, nil
	m.loadSeq++
	ctx := m.ctx
	return tea.Batch(m.spin.Tick, func() tea.Msg {
		done.err = run(ctx)
		return done
	})
}

func (m *Model) launch(p core.Project) tea.Cmd {
	title := p.DisplayTitle()
	if p.Missing {
		m.dialog = newRemoveDialog(p)
		return nil
	}
	if p.Running {
		focus := m.cfg.focus
		return func() tea.Msg {
			return doneMsg{err: focus(p.RunningPID), failure: "Could not switch to " + title}
		}
	}
	if m.isStarting(p) {
		return m.say(title+" is already starting", false)
	}
	if m.snap.EditorMissing(p) {
		return m.installEditor(p)
	}
	return m.start("Launching "+title+"...",
		func(ctx context.Context) error { return m.client.OpenProject(ctx, p.Path) },
		doneMsg{
			failure:  "Could not launch " + title,
			done:     "Launched " + title,
			reload:   true,
			launched: p.Path,
		})
}

// installEditor hands over to Unity Hub, which asks before it installs.
func (m *Model) installEditor(p core.Project) tea.Cmd {
	url, open := p.InstallURL(), m.cfg.open
	if url == "" {
		return m.fail("Install Unity " + p.Version + " in Unity Hub")
	}
	return func() tea.Msg {
		return doneMsg{
			err:     open(url, false),
			failure: "Could not open Unity Hub",
			done:    "Opened Unity Hub to install " + p.Version,
		}
	}
}

func (m *Model) closeEditor(p core.Project) tea.Cmd {
	if !p.Running {
		return nil
	}
	title := p.DisplayTitle()
	return m.start("Closing "+title+"...",
		func(ctx context.Context) error { return m.client.CloseProject(ctx, p.Path) },
		doneMsg{failure: "Could not close " + title, done: "Closed " + title, reload: true})
}

func (m *Model) toggleFavorite(p core.Project) tea.Cmd {
	return m.start("Updating favorites...",
		func(ctx context.Context) error { return m.client.SetPinned(ctx, p.Path, !p.IsFavorite) },
		doneMsg{failure: "Could not update favorites", reload: true})
}

func (m *Model) remove(p core.Project) tea.Cmd {
	title := p.DisplayTitle()
	return m.start("Removing "+title+"...",
		func(ctx context.Context) error { return m.client.RemoveProject(ctx, p.Path) },
		doneMsg{failure: "Could not remove " + title, done: "Removed " + title + " from Hub", reload: true})
}

func (m *Model) add(dir string) tea.Cmd {
	name := filepath.Base(dir)
	return m.start("Adding "+name+"...",
		func(ctx context.Context) error { return m.client.AddProject(ctx, dir) },
		doneMsg{failure: "Could not add " + name, done: "Added " + name, selected: dir, reload: true})
}

func (m *Model) openFolder(p core.Project) tea.Cmd {
	open := m.cfg.open
	return func() tea.Msg {
		return doneMsg{err: open(p.Path, true), failure: "Could not open the folder of " + p.DisplayTitle()}
	}
}

func (m *Model) openSolution(p core.Project) tea.Cmd {
	open := m.cfg.open
	return func() tea.Msg {
		done := doneMsg{failure: "Could not open the solution of " + p.DisplayTitle()}
		solution := core.FindSolutionFile(p.Path)
		if solution == "" {
			done.err = errors.New("no .slnx or .sln file in the project folder")
			return done
		}
		done.err = open(solution, false)
		if done.err == nil {
			done.done = "Opened " + filepath.Base(solution)
		}
		return done
	}
}

func (m *Model) finish(msg doneMsg) tea.Cmd {
	switch {
	case msg.err != nil:
		// Opening a folder or solution can end while another action runs.
		if msg.reload {
			m.working = ""
		}
		return m.fail(msg.failure + ": " + errMessage(msg.err))
	case msg.reload:
		m.doneText, m.selectPath = msg.done, msg.selected
		m.watchUntil = m.cfg.now().Add(watchFor)
		if msg.launched != "" {
			m.starting[core.NormalizePathKey(msg.launched)] = m.cfg.now()
			return tea.Batch(m.load(false), m.watch())
		}
		return m.load(false)
	case msg.done != "":
		return m.say(msg.done, false)
	}
	return nil
}

// startingFor is how long a launch is looked at often. A first import can
// take longer: the project stays Starting and is looked at less often until
// startingLimit.
const startingFor = time.Minute

// startingLimit is how long a launched project stays Starting while Unity
// opens it. A large project's first import can take several minutes before
// the editor shows up as running.
const startingLimit = 10 * time.Minute

// How often running editors are looked at: quickly while a first import is
// likely to finish soon, then less often so a long import does not start the
// CLI hundreds of times.
const (
	startingQuickEvery = 2 * time.Second
	startingSlowEvery  = 10 * time.Second
	closeEvery         = 3 * time.Second
)

type (
	watchMsg   struct{} // time for another look at what runs
	runningMsg struct {
		running []core.RunningEditor
		err     error
		seq     int
	}
)

func (m Model) startingAge(p core.Project) (time.Duration, bool) {
	at, ok := m.starting[core.NormalizePathKey(p.Path)]
	if !ok || p.Running {
		return 0, false
	}
	age := m.cfg.now().Sub(at)
	if age >= startingLimit {
		return 0, false
	}
	return age, true
}

func (m Model) isStarting(p core.Project) bool {
	_, ok := m.startingAge(p)
	return ok
}

func (m Model) anyStarting() bool {
	for _, p := range m.snap.Projects {
		if m.isStarting(p) {
			return true
		}
	}
	return false
}

// lookEvery says how soon to look at running editors again, and whether a
// look is needed at all.
func (m Model) lookEvery() (time.Duration, bool) {
	every, ok := time.Duration(0), false
	for _, p := range m.snap.Projects {
		age, starting := m.startingAge(p)
		if !starting {
			continue
		}
		d := startingSlowEvery
		if age < startingFor {
			d = startingQuickEvery
		}
		if !ok || d < every {
			every, ok = d, true
		}
	}
	if m.mayClose() && (!ok || closeEvery < every) {
		every, ok = closeEvery, true
	}
	return every, ok
}

func (m *Model) watch() tea.Cmd {
	if m.watching {
		return nil
	}
	every, ok := m.lookEvery()
	if !ok {
		return nil
	}
	m.watching = true
	return m.cfg.tick(every, func(time.Time) tea.Msg { return watchMsg{} })
}

// check looks again for what the user is waiting to see: a launched project
// that comes up, or an editor that closes. Only one look runs at a time.
func (m *Model) check() tea.Cmd {
	m.watching = false
	if !m.anyStarting() && !m.mayClose() {
		return nil
	}
	if m.looking {
		return nil
	}
	if m.working != "" {
		return m.watch()
	}
	m.looking = true
	ctx, client, seq := m.ctx, m.client, m.loadSeq
	return func() tea.Msg {
		running, err := client.ListRunningEditors(ctx)
		return runningMsg{running, err, seq}
	}
}

// watchFor is how long after the user came back an editor that closes is
// noticed. Its window goes some seconds before its process does.
const watchFor = time.Minute

func (m Model) mayClose() bool {
	return len(m.snap.Running) > 0 && m.cfg.now().Before(m.watchUntil)
}

// checkRunning loads everything again when a launched project has come up or
// an editor has closed.
func (m *Model) checkRunning(msg runningMsg) tea.Cmd {
	m.looking = false
	if msg.err != nil || msg.seq != m.loadSeq || m.working != "" {
		return m.watch()
	}
	up := map[string]bool{}
	for _, r := range msg.running {
		up[core.NormalizePathKey(r.ProjectPath)] = true
	}
	changed := false
	for _, p := range m.snap.Projects {
		if m.isStarting(p) && up[core.NormalizePathKey(p.Path)] {
			changed = true
		}
	}
	for _, r := range m.snap.Running {
		if !up[core.NormalizePathKey(r.ProjectPath)] {
			changed = true
		}
	}
	if changed {
		return m.load(true)
	}
	return m.watch()
}
func (m *Model) fail(text string) tea.Cmd { return m.say(text, true) }

func (m *Model) say(text string, failed bool) tea.Cmd {
	m.notice = &notice{failed: failed, text: text}
	m.noticeSeq++
	seq, wait := m.noticeSeq, 3*time.Second
	if failed {
		wait = 8 * time.Second
	}
	return m.cfg.tick(wait, func(time.Time) tea.Msg { return noticeExpireMsg{seq} })
}

func (m *Model) load(silent bool) tea.Cmd {
	m.loadSeq++
	ctx, client, seq := m.ctx, m.client, m.loadSeq
	return func() tea.Msg { return workspaceMsg{core.Load(ctx, client), seq, silent} }
}

// returned loads again when the user comes back to the terminal, because they
// may have been in Unity or Hub.
func (m *Model) returned() tea.Cmd {
	m.watchUntil = m.cfg.now().Add(watchFor)
	if m.working != "" || m.cfg.now().Sub(m.loadedAt) < 2*time.Second {
		return nil
	}
	m.loadedAt = m.cfg.now()
	return m.load(true)
}

func (m *Model) refresh() tea.Cmd {
	if m.working != "" {
		return nil
	}
	m.working, m.notice = "Refreshing...", nil
	return tea.Batch(m.spin.Tick, m.load(false))
}

// applyWorkspace takes a fresh load. A list that failed to load keeps the last
// good rows.
func (m *Model) applyWorkspace(next core.Snapshot, silent bool) tea.Cmd {
	path, version := m.selectedPath(), ""
	if e, ok := m.selectedEditor(); ok {
		version = e.Version
	}
	if m.selectPath != "" && m.menu == nil {
		path = m.selectPath
	}
	failure := errors.Join(next.ProjectsErr, next.EditorsErr, next.RunningErr)
	first := next.ProjectsErr
	if first == nil {
		first = next.EditorsErr
	}
	if first == nil {
		first = next.RunningErr
	}
	keep(&next.Projects, &next.ProjectsErr, m.snap.Projects, &m.loaded.projects)
	keep(&next.Editors, &next.EditorsErr, m.snap.Editors, &m.loaded.editors)
	keep(&next.Running, &next.RunningErr, m.snap.Running, &m.loaded.running)
	next.Correlate()
	m.snap = next
	for _, p := range next.Projects {
		if p.Running {
			delete(m.starting, core.NormalizePathKey(p.Path))
		}
	}
	for i, e := range next.Editors {
		if e.Version == version {
			m.editors.sel = i
		}
	}
	m.rebuild(path)
	m.keepMenu(path)

	m.loadedAt = m.cfg.now()
	var watch tea.Cmd
	if _, ok := m.lookEvery(); ok {
		watch = m.watch()
	}
	if silent {
		return watch
	}
	done := m.doneText
	m.working, m.doneText, m.selectPath = "", "", ""
	switch {
	case done != "" && failure != nil:
		return tea.Batch(watch, m.fail(done+", but could not refresh: "+errMessage(first)))
	case done != "":
		return tea.Batch(watch, m.say(done, false))
	case failure != nil:
		return tea.Batch(watch, m.fail("Could not refresh: "+errMessage(first)))
	}
	return watch
}

// keepMenu brings an open menu up to date after a reload. It closes when its
// project or the selected action is gone, so Enter never does something else.
func (m *Model) keepMenu(path string) {
	if m.menu == nil {
		return
	}
	id := m.menu.Selected()
	m.menu = nil
	p, ok := m.selectedProject()
	if !ok || p.Path != path {
		return
	}
	m.openMenu(p, m.menuX)
	if !m.menu.Select(id) {
		m.menu = nil
	}
}

func keep[T any](next *[]T, err *error, last []T, loaded *bool) {
	if *err == nil {
		*loaded = true
		return
	}
	if *loaded {
		*next, *err = last, nil
	}
}
