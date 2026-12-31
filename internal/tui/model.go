package tui

import (
	"context"
	"os"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/ui"
	"github.com/maoyeedy/unilaunch/internal/window"
)

type tabID int

const (
	tabProjects tabID = iota
	tabEditors
)

type focusArea int

const (
	focusList focusArea = iota
	focusSearch
	focusEditorProjects
)

type modelConfig struct {
	colors    ui.Colors
	tick      func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	now       func() time.Time
	home      string
	open      func(path string, isDir bool) error
	focus     func(pid int) error // brings a program's window to the front
	query     string              // what the picker searches for at the start
	titleOnly bool                // the picker matches project titles only
}

// notice is a message about something that just finished.
type notice struct {
	failed bool
	text   string
}

type (
	workspaceMsg struct {
		snap   core.Snapshot
		seq    int
		silent bool // nobody asked for it, so a failure is not news
	}
	noticeExpireMsg struct{ seq int }
)

// Model is the Bubble Tea model of the launcher.
type Model struct {
	ctx    context.Context
	cancel context.CancelFunc
	client *core.Client
	cfg    modelConfig

	theme ui.Theme

	w, h        int
	tab         tabID
	focus       focusArea
	hideDetails bool
	hover       string

	snap     core.Snapshot
	loaded   struct{ projects, editors, running bool }
	shown    []core.Project // projects that match the search, sorted
	projects cursor
	search   textinput.Model
	sortCol  core.SortColumn
	sortDesc bool

	editors        cursor
	editorProjects cursor

	working    string // what is running now; empty when idle
	spin       spinner.Model
	notice     *notice
	noticeSeq  int
	doneText   string // notice to show when the reload after an action ends
	selectPath string // project to select when that reload ends
	loadSeq    int    // counts loads and actions; an older load is out of date
	loadedAt   time.Time

	menu   *ui.Menu
	menuX  int
	dialog dialog

	clicks ui.Clicks

	starting map[string]time.Time // when each project was launched, until it runs
	watching bool                 // a watchMsg is on its way
	looking  bool                 // a look at running editors is on its way

	watchUntil time.Time // until when an editor that closes is looked for
}

func newModel(ctx context.Context, cancel context.CancelFunc, client *core.Client, snap core.Snapshot, cfg modelConfig) Model {
	if ctx == nil {
		ctx = context.Background()
	}
	if cfg.tick == nil {
		cfg.tick = tea.Tick
	}
	if cfg.now == nil {
		cfg.now = time.Now
	}
	if cfg.open == nil {
		cfg.open = OpenPath
	}
	if cfg.focus == nil {
		cfg.focus = window.Focus
	}
	if cfg.home == "" {
		cfg.home, _ = os.UserHomeDir()
	}
	m := Model{
		ctx: ctx, cancel: cancel, client: client, cfg: cfg,
		snap:     snap,
		search:   ui.NewInput("Search projects"),
		spin:     spinner.New(spinner.WithSpinner(spinner.Line)),
		sortCol:  core.SortRecent,
		sortDesc: true,
		starting: map[string]time.Time{},
	}
	m.loaded.projects = snap.ProjectsErr == nil
	m.loaded.editors = snap.EditorsErr == nil
	m.loaded.running = snap.RunningErr == nil
	m.snap.Correlate()
	m.loadedAt = cfg.now()
	m.applyTheme()
	m.rebuild("")
	return m
}

// Init asks the terminal for its colours.
func (m Model) Init() tea.Cmd { return m.cfg.colors.Ask() }

func (m *Model) applyTheme() {
	m.theme = m.cfg.colors.Theme()
	m.theme.StyleInput(&m.search)
	if d, ok := m.dialog.(*addDialog); ok {
		m.theme.StyleInput(&d.input)
	}
}

// rebuild filters and sorts again, keeping path selected when it is listed.
func (m *Model) rebuild(path string) {
	if path == "" {
		path = m.selectedPath()
	}
	if m.cfg.titleOnly {
		m.shown = core.FilterByName(m.snap.Projects, m.search.Value())
	} else {
		m.shown = core.Filter(m.snap.Projects, m.search.Value())
	}
	core.SortBy(m.shown, m.sortCol, m.sortDesc)
	if q := strings.ToLower(strings.TrimSpace(m.search.Value())); q != "" && !m.cfg.titleOnly {
		// A name match beats a match in the path or version.
		inName := func(p core.Project) bool { return strings.Contains(strings.ToLower(p.DisplayTitle()), q) }
		sort.SliceStable(m.shown, func(i, j int) bool { return inName(m.shown[i]) && !inName(m.shown[j]) })
	}
	if i := indexOfPath(m.shown, path); i >= 0 {
		m.projects.sel = i
	}
	m.fit()
}

func indexOfPath(list []core.Project, path string) int {
	want := core.NormalizePathKey(path)
	if want == "" {
		return -1
	}
	for i := range list {
		if core.NormalizePathKey(list[i].Path) == want {
			return i
		}
	}
	return -1
}

func (m Model) selectedProject() (core.Project, bool) {
	if m.projects.sel >= len(m.shown) {
		return core.Project{}, false
	}
	return m.shown[m.projects.sel], true
}

func (m Model) selectedPath() string {
	p, _ := m.selectedProject()
	return p.Path
}

func (m Model) selectedEditor() (core.Editor, bool) {
	if m.editors.sel >= len(m.snap.Editors) {
		return core.Editor{}, false
	}
	return m.snap.Editors[m.editors.sel], true
}

// projectsUsing lists the projects made with an editor version, newest first.
func (m Model) projectsUsing(version string) []core.Project {
	var out []core.Project
	for _, p := range m.snap.Projects {
		if version != "" && strings.EqualFold(p.Version, version) {
			out = append(out, p)
		}
	}
	at := func(p core.Project) int64 {
		if p.LastModified == nil {
			return 0
		}
		return *p.LastModified
	}
	sort.SliceStable(out, func(i, j int) bool { return at(out[i]) > at(out[j]) })
	return out
}

func (m Model) editorProjectList() []core.Project {
	e, _ := m.selectedEditor()
	return m.projectsUsing(e.Version)
}

// activeList returns the cursor that navigation keys move, and its size.
func (m *Model) activeList() (c *cursor, n, rows int) {
	lay := m.layout()
	switch {
	case m.tab == tabProjects:
		return &m.projects, len(m.shown), lay.Rows
	case m.focus == focusEditorProjects:
		return &m.editorProjects, len(m.editorProjectList()), lay.editorProjectRows()
	default:
		return &m.editors, len(m.snap.Editors), lay.Rows
	}
}

// fit makes every cursor valid for the current data and window size.
func (m *Model) fit() {
	lay := m.layout()
	using := m.editorProjectList()
	m.projects.fit(len(m.shown), lay.Rows)
	m.editors.fit(len(m.snap.Editors), lay.Rows)
	m.editorProjects.fit(len(using), lay.editorProjectRows())
	if m.focus == focusEditorProjects && (len(using) == 0 || lay.editorProjectRows() == 0) {
		m.setFocus(focusList)
	}
	if d, ok := m.dialog.(*addDialog); ok {
		d.list.fit(len(d.rows), d.visible(m.h))
	}
}

// listActive reports whether Enter acts on the list and not on something over
// it.
func (m Model) listActive() bool { return m.dialog == nil && m.menu == nil }

func (m *Model) setFocus(f focusArea) {
	m.focus = f
	if f == focusSearch {
		m.search.Focus()
		return
	}
	m.search.Blur()
}

func (m *Model) showTab(t tabID) {
	m.tab = t
	m.setFocus(focusList)
	m.fit()
}
