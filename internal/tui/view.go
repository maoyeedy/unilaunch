package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/text"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

// belowRows is the room the details take below the list: rule, three lines,
// gap, buttons, gap.
const belowRows = 7

// layout is where things go in a window of the current size.
type layout struct {
	ui.Layout
	usingAt int // rows from the details top to an editor's projects
}

func (m Model) layout() layout {
	headerY := 2
	if m.tab == tabProjects {
		headerY = 4 // the search field comes first
	}
	l := layout{
		Layout: ui.LayoutSpec{
			W: m.w, H: m.h, HeaderY: headerY,
			ListShare: ui.ListFirst, BelowRows: belowRows,
			NoDetails: m.hideDetails,
		}.Layout(),
		usingAt: 5,
	}
	if m.mixedArch() {
		l.usingAt = 7
	}
	return l
}

func (l layout) editorProjectRows() int {
	if !l.Side {
		return 0
	}
	return max(0, l.RowsY+l.Rows-l.Detail.Min.Y-l.usingAt)
}

// View renders the current frame.
func (m Model) View() tea.View {
	v := tea.View{AltScreen: true, WindowTitle: "unilaunch", MouseMode: tea.MouseModeAllMotion, ReportFocus: true}
	if m.w <= 0 || m.h <= 0 || !m.cfg.colors.Ready() {
		return v
	}
	f := m.frame()
	v.SetContent(f.String())
	v.Cursor = f.Cursor
	return v
}

// frame draws the whole screen. Clicks look positions up in the same frame.
func (m Model) frame() *ui.Frame {
	f := ui.NewFrame(m.w, m.h)
	lay := m.layout()
	if lay.TooSmall {
		f.TooSmall(m.theme)
		return f
	}
	if m.listActive() {
		f.Hover = m.hover
	}
	m.drawTopBar(f)
	if m.tab == tabProjects {
		m.drawSearch(f, lay)
		m.drawProjects(f, lay)
	} else {
		m.drawEditors(f, lay)
	}
	f.Divide(m.theme, lay.Layout)
	m.drawDetails(f, lay)
	msg, failed := m.footer()
	f.Footer(m.theme, m.hints(), msg, failed)
	switch {
	case m.dialog != nil:
		f.Recede(m.theme)
		f.Hover = m.hover
		m.dialog.draw(f, m)
	case m.menu != nil:
		m.menu.Draw(f, m.theme)
	}
	return f
}

func (m Model) footer() (msg string, failed bool) {
	switch {
	case m.working != "":
		msg = m.spin.View() + " " + m.working
	case m.notice != nil && m.notice.failed:
		msg, failed = m.notice.text, true
	case m.notice != nil:
		msg = m.notice.text
	}
	return text.Sanitize(msg), failed
}

func (m Model) drawTopBar(f *ui.Frame) {
	t := m.theme
	f.Put(0, 0, t.Text(t.Surface).Render(strings.Repeat(" ", m.w)))
	if m.tab == tabProjects && t.Tinted() {
		f.Put(0, 0, " ") // the open tab reaches the window's edge
	}
	x := 1
	tab := func(id, label string, n int, open bool) {
		s := t.Tab(label, strconv.Itoa(n), open, f.Hover == "cmd:"+id)
		f.Zone("cmd:"+id, x, 0, s)
		x += ui.Width(s)
	}
	tab(cmdProjects, "Projects", len(m.snap.Projects), m.tab == tabProjects)
	tab(cmdEditors, "Editors", len(m.snap.Editors), m.tab == tabEditors)

	right := m.w - 1
	label := lookup(cmdAdd).label
	if w := ui.Width(label) + 2; right-w > x {
		right -= w
		f.Button(t, right, 0, "cmd:"+cmdAdd, label, ui.Secondary)
		right--
	}
}

func (m Model) drawSearch(f *ui.Frame, lay layout) {
	focused := m.focus == focusSearch && m.menu == nil
	note := ""
	if len(m.shown) < len(m.snap.Projects) {
		note = ui.Count(len(m.shown), len(m.snap.Projects))
	}
	f.Search(m.theme, ui.FieldX, 2, lay.ListW-2, "cmd:"+cmdSearch, "/", note, m.search, focused)
}

type projectColumns struct{ title, version, pipeline, modified ui.Span }

// projectColumns lays out the list from the right. Columns that do not fit are
// left out, and the details then show them instead.
func columnsFor(w int) projectColumns {
	var c projectColumns
	cols := ui.NewColumns(w)
	if w >= 50 {
		c.modified = cols.Take(10)
	}
	if w >= 68 {
		c.pipeline = cols.Take(10)
	}
	c.version = cols.Take(16)
	c.title = cols.Rest()
	return c
}

// sortID gives a core sort column its id in ui.Table. Zero means "does not
// sort" there, but SortRecent is zero in core.
func sortID(col core.SortColumn) int {
	if col == core.SortRecent {
		return int(core.SortPipeline) + 1
	}
	return int(col)
}

func sortColumn(id int) core.SortColumn {
	if id == sortID(core.SortRecent) {
		return core.SortRecent
	}
	return core.SortColumn(id)
}

func (m Model) drawProjects(f *ui.Frame, lay layout) {
	t, cols := m.theme, columnsFor(lay.ListW)
	ui.Table{
		Y: lay.HeaderY, W: lay.ListW, Rows: lay.Rows,
		Cols: []ui.Column{
			{Span: cols.title, Title: "Project", Sort: sortID(core.SortTitle)},
			{Span: cols.version, Title: "Editor version", Sort: sortID(core.SortVersion)},
			{Span: cols.pipeline, Title: "Pipeline", Sort: sortID(core.SortPipeline)},
			{Span: cols.modified, Title: "Modified", Right: true, Sort: sortID(core.SortRecent)},
		},
		Sort: sortID(m.sortCol), Desc: m.sortDesc,
		Off: m.projects.off, N: len(m.shown),
	}.Draw(f, t, func(i, y int) {
		f.Zone("project:"+strconv.Itoa(i), 0, y, m.projectRow(i, cols, lay.ListW))
	})
	switch {
	case len(m.shown) > 0:
	case m.search.Value() != "":
		f.Empty(t, 0, lay.RowsY, lay.ListW, "No project matches \""+text.Sanitize(m.search.Value())+"\"", "Press esc to clear the search")
	case m.snap.ProjectsErr != nil:
		f.Empty(t, 0, lay.RowsY, lay.ListW, "Could not load projects", text.Sanitize(errMessage(m.snap.ProjectsErr)), "Press r to try again")
	default:
		f.Empty(t, 0, lay.RowsY, lay.ListW, "No projects yet", "Press a to add a Unity project folder")
	}
}

// lastCell is a project's Modified column: its age, or a state that matters more.
func (m Model) lastCell(p core.Project) (string, lipgloss.Style) {
	switch t := m.theme; {
	case p.Missing:
		return "Missing", t.Tone(t.Danger, ui.None)
	case m.isStarting(p):
		return "Starting", t.Tone(t.Success, ui.None)
	case p.Running:
		return "Running", t.Tone(t.Success, ui.None)
	default:
		return core.FormatRelativeTime(p.LastModified, m.cfg.now()), t.Muted(ui.None)
	}
}

func (m Model) projectRow(i int, cols projectColumns, w int) string {
	p, t := m.shown[i], m.theme
	base := t.Text(ui.None)
	title, second := base, t.Muted(ui.None)
	version, star := second, t.Tone(t.Warning, ui.None)
	ver := versionText(p)
	last, lastStyle := m.lastCell(p)
	if m.snap.EditorMissing(p) {
		ver, version = ver+" !", t.Tone(t.Warning, ui.None)
	}
	if i == m.projects.sel {
		base = t.Selected(m.listActive())
		title, second, version, star, lastStyle = base, base, base, base, base
	}
	segs := make([]ui.Seg, 0, 5)
	if p.IsFavorite {
		segs = append(segs, ui.Seg{X: ui.StarX, Text: "\u2605", Style: star})
	}
	query := strings.TrimSpace(m.search.Value())
	name := ui.Truncate(text.Sanitize(p.DisplayTitle()), cols.title.W)
	segs = append(segs, ui.Seg{X: ui.TextX, Text: name, Style: title, Marks: ui.Marks(name, query)})
	ver = ui.Truncate(ver, cols.version.W)
	verMarks := ui.Marks(ver, query)
	if cols.modified.W == 0 && (p.Missing || p.Running) {
		ver, version, verMarks = ui.Truncate(last, cols.version.W), lastStyle, nil
	}
	segs = append(segs, ui.Seg{X: cols.version.X, Text: ver, Style: version, Marks: verMarks})
	if cols.pipeline.W > 0 {
		pipeline := ui.Truncate(text.Sanitize(core.PipelineName(p.RenderPipeline)), cols.pipeline.W)
		segs = append(segs, ui.Seg{X: cols.pipeline.X, Text: pipeline, Style: second, Marks: ui.Marks(pipeline, query)})
	}
	if cols.modified.W > 0 {
		x := cols.modified.X + cols.modified.W - ui.Width(last)
		segs = append(segs, ui.Seg{X: x, Text: last, Style: lastStyle})
	}
	return ui.Line(w, base, segs...)
}

func versionText(p core.Project) string {
	if p.Version == "" {
		return "unknown"
	}
	return text.Sanitize(p.Version)
}

func editorColumns(w int) (version, modules, projects ui.Span) {
	const modulesX = 28
	cols := ui.NewColumns(w)
	projects = cols.Take(len("Projects"))
	if w-1-len("Projects")-modulesX >= 12 {
		modules = cols.Take(w - 1 - len("Projects") - modulesX - 2)
	}
	version = cols.Rest()
	return
}

func (m Model) drawEditors(f *ui.Frame, lay layout) {
	t := m.theme
	versionCol, modules, projects := editorColumns(lay.ListW)
	ui.Table{
		Y: lay.HeaderY, W: lay.ListW, Rows: lay.Rows,
		Cols: []ui.Column{
			{Span: versionCol, Title: "Version"},
			{Span: modules, Title: "Modules"},
			{Span: projects, Title: "Projects", Right: true},
		},
		Off: m.editors.off, N: len(m.snap.Editors),
	}.Draw(f, t, func(i, y int) {
		e := m.snap.Editors[i]
		base, second := t.Text(ui.None), t.Muted(ui.None)
		state := second
		if e.Running {
			state = t.Tone(t.Success, ui.None)
		}
		if i == m.editors.sel {
			base = t.Selected(m.listActive() && m.focus != focusEditorProjects)
			second, state = base, base
		}
		version := text.Sanitize(e.Version)
		segs := []ui.Seg{{X: ui.TextX, Text: version, Style: base}}
		if s := editorState(e); s != "" {
			segs = append(segs, ui.Seg{X: ui.TextX + ui.Width(version) + 2, Text: s, Style: state})
		}
		if modules.W > 0 {
			segs = append(segs, ui.Seg{X: modules.X, Text: ui.Truncate(text.Sanitize(core.ModuleNames(e)), modules.W), Style: second})
		}
		n := strconv.Itoa(len(m.projectsUsing(e.Version)))
		segs = append(segs, ui.Seg{X: projects.X + projects.W - ui.Width(n), Text: n, Style: second})
		f.Zone("editor:"+strconv.Itoa(i), 0, y, ui.Line(lay.ListW, base, segs...))
	})
	if len(m.snap.Editors) > 0 {
		return
	}
	if m.snap.EditorsErr != nil {
		f.Empty(t, 0, lay.RowsY, lay.ListW, "Could not load editors", text.Sanitize(errMessage(m.snap.EditorsErr)), "Press r to try again")
		return
	}
	f.Empty(t, 0, lay.RowsY, lay.ListW, "No Unity editors installed", "Install one from Unity Hub, then press r")
}

func editorState(e core.Editor) string {
	switch {
	case e.Running:
		return "Running"
	case e.IsDefault:
		return "Default"
	}
	return ""
}

// hints are the few keys worth knowing here. Everything else is in the menu,
// next to its key.
func (m Model) hints() []ui.Hint {
	enter := "launch"
	if p, ok := m.selectedProject(); ok {
		enter = m.enterHint(p)
	}
	of := func(ids ...string) (out []ui.Hint) {
		for _, id := range ids {
			c := lookup(id)
			out = append(out, ui.Hint{ID: "cmd:" + id, Key: c.shown(), Word: c.hint})
		}
		return out
	}
	switch {
	case m.focus == focusSearch && len(m.shown) == 0:
		return []ui.Hint{{Key: "esc", Word: "clear"}}
	case m.focus == focusSearch:
		return []ui.Hint{{Key: "enter", Word: enter}, {Key: "up/down", Word: "select"}, {Key: "esc", Word: "clear"}}
	case m.tab == tabProjects && len(m.shown) == 0:
		return of(cmdSearch, cmdHelp)
	case m.focus == focusEditorProjects:
		return append([]ui.Hint{{Key: "enter", Word: "go to project"}, {Key: "esc", Word: "back"}}, of(cmdHelp)...)
	case m.tab == tabEditors && m.layout().editorProjectRows() > 0:
		return append([]ui.Hint{{Key: "enter", Word: "choose project"}}, of(cmdSwitch, cmdHelp)...)
	case m.tab == tabEditors:
		return of(cmdSwitch, cmdHelp)
	}
	return append([]ui.Hint{{ID: "cmd:" + cmdLaunch, Key: "enter", Word: enter}}, of(cmdSearch, cmdMenu, cmdHelp)...)
}
