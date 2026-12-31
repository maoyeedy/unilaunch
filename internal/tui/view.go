package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/text"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

// Window sizes.
const (
	MinWidth  = 40
	MinHeight = 20
	sideWidth = 100 // from here the details sit beside the list, not below it
)

// layout is where things go in a window of the current size.
type layout struct {
	tooSmall bool
	side     bool // details beside the list
	below    bool // details below the list
	listW    int  // list columns; the divider or scroll mark is at x = listW
	headerY  int
	rowsY    int
	rows     int
	detailX  int
	detailW  int
	detailY  int
	usingAt  int // rows from the details top to an editor's projects
}

const belowRows = 7 // rule, three lines, gap, buttons, gap

func (m Model) layout() layout {
	l := layout{
		tooSmall: m.w < MinWidth || m.h < MinHeight,
		listW:    m.w - 1,
		headerY:  2,
		detailY:  2,
		usingAt:  5,
	}
	if m.mixedArch() {
		l.usingAt = 7
	}
	if m.tab == tabProjects {
		l.headerY = 4 // the search field comes first
	}
	l.rowsY = l.headerY + 2
	bottom := m.h - 1
	switch {
	case m.hideDetails:
	case m.w >= sideWidth:
		l.side = true
		l.listW = clamp(m.w*3/5, 0, 96)
		l.detailX = l.listW + 3
		l.detailW = m.w - l.detailX - 2
	default:
		l.below = true
		bottom -= belowRows
		l.detailX, l.detailY = 2, bottom+1
		l.detailW = m.w - 4
	}
	l.rows = max(0, bottom-l.rowsY)
	return l
}

func (l layout) editorProjectRows() int {
	if !l.side {
		return 0
	}
	return max(0, l.rowsY+l.rows-l.detailY-l.usingAt)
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
	if lay.tooSmall {
		msg := fmt.Sprintf("Window too small (%dx%d needed)", MinWidth, MinHeight)
		f.Put(max(0, (m.w-text.Width(msg))/2), m.h/2, m.theme.Text(ui.None).Render(msg))
		return f
	}
	m.drawTopBar(f)
	if m.tab == tabProjects {
		m.drawSearch(f, lay)
		m.drawProjects(f, lay)
	} else {
		m.drawEditors(f, lay)
	}
	m.drawDetails(f, lay)
	m.drawFooter(f)
	switch {
	case m.dialog != nil:
		f.Recede(m.theme)
		m.dialog.draw(f, m)
	case m.menu != nil:
		m.menu.Draw(f, m.theme)
	}
	return f
}

func (m Model) hovered(id string) bool { return m.hover == id && m.listActive() }

func (m Model) button(f *ui.Frame, x, y int, id, label string, kind ui.ButtonKind) int {
	zone := "cmd:" + id
	if kind == ui.Disabled {
		zone = ""
	}
	f.Zone(zone, x, y, m.theme.Button(label, kind, m.hovered(zone), ui.None))
	return x + text.Width(label) + 2
}

func (m Model) drawTopBar(f *ui.Frame) {
	t := m.theme
	f.Put(0, 0, t.Text(t.Surface).Render(strings.Repeat(" ", m.w)))
	if m.tab == tabProjects && t.Tinted() {
		f.Put(0, 0, " ") // the open tab reaches the window's edge
	}
	x := 1
	tab := func(id, label string, n int, open bool) {
		s := t.Tab(label, strconv.Itoa(n), open, m.hovered("cmd:"+id))
		f.Zone("cmd:"+id, x, 0, s)
		x += text.Width(s)
	}
	tab(cmdProjects, "Projects", len(m.snap.Projects), m.tab == tabProjects)
	tab(cmdEditors, "Editors", len(m.snap.Editors), m.tab == tabEditors)

	right := m.w - 1
	put := func(id string) {
		label := lookup(id).label
		if w := text.Width(label) + 2; right-w > x {
			right -= w
			m.button(f, right, 0, id, label, ui.Secondary)
			right--
		}
	}
	put(cmdAdd)
}

func (m Model) drawSearch(f *ui.Frame, lay layout) {
	t := m.theme
	focused := m.focus == focusSearch
	note := ""
	if m.search.Value() != "" {
		note = fmt.Sprintf("%d of %d", len(m.shown), len(m.snap.Projects))
	}
	w := lay.listW - 2
	f.Zone("cmd:"+cmdSearch, 1, 2, t.Field(w, "/", note, focused))
	drawInput(f, m.search, 1+ui.FieldText, 2, w-ui.FieldText-text.Width(note)-3, focused && m.menu == nil)
}

// drawList draws a table's header, rule, rows and scroll mark.
func (m Model) drawList(f *ui.Frame, lay layout, head []ui.Seg, c cursor, n int, row func(i int)) {
	t := m.theme
	f.Put(0, lay.headerY, ui.Line(lay.listW, t.Text(ui.None), head...))
	f.Rule(t, 0, lay.headerY+1, lay.listW, ui.None)
	if lay.side {
		for y := 2; y < m.h-1; y++ {
			f.Put(lay.listW, y, t.Tone(t.Line, ui.None).Render("\u2502"))
		}
	}
	for i := c.off; i < min(n, c.off+lay.rows); i++ {
		row(i)
	}
	if n > lay.rows && lay.rows > 0 {
		size := max(1, lay.rows*lay.rows/n)
		top := c.off * (lay.rows - size) / max(1, n-lay.rows)
		for i := range size {
			f.Put(lay.listW, lay.rowsY+top+i, t.Muted(ui.None).Render("\u2503"))
		}
	}
}

func (m Model) drawEmpty(f *ui.Frame, lay layout, lines ...string) {
	for i, s := range lines {
		st := m.theme.Text(ui.None)
		if i > 0 {
			st = m.theme.Muted(ui.None)
		}
		f.Put(4, lay.rowsY+1+i, st.Render(text.Truncate(text.Sanitize(s), lay.listW-5)))
	}
}

type span struct{ x, w int }

// projectColumns lays out the list from the right. Columns that do not fit are
// left out, and the details then show them instead.
type projectColumns struct{ title, version, pipeline, modified span }

func columnsFor(w int) projectColumns {
	var c projectColumns
	right := w - 1
	take := func(width int) span {
		s := span{right - width, width}
		right = s.x - 2
		return s
	}
	if w >= 50 {
		c.modified = take(10)
	}
	if w >= 68 {
		c.pipeline = take(10)
	}
	c.version = take(16)
	c.title = span{4, right - 4}
	return c
}

func (m Model) drawProjects(f *ui.Frame, lay layout) {
	t, cols := m.theme, columnsFor(lay.listW)
	m.drawList(f, lay, nil, m.projects, len(m.shown), func(i int) {
		f.Zone("project:"+strconv.Itoa(i), 0, lay.rowsY+i-m.projects.off, m.projectRow(i, cols, lay.listW))
	})
	type column struct {
		label string
		sort  core.SortColumn
		span
	}
	for _, c := range []column{
		{"Project", core.SortTitle, cols.title},
		{"Editor version", core.SortVersion, cols.version},
		{"Pipeline", core.SortPipeline, cols.pipeline},
		{"Modified", core.SortRecent, cols.modified},
	} {
		if c.w == 0 {
			continue
		}
		label, st := c.label, t.Muted(ui.None)
		if c.sort == m.sortCol {
			mark := " \u25b4"
			if m.sortDesc {
				mark = " \u25be"
			}
			label, st = label+mark, t.Strong(ui.None)
		}
		pad := text.PadRight
		if c.sort == core.SortRecent {
			pad = text.PadLeft
		}
		f.Zone("sort:"+strconv.Itoa(int(c.sort)), c.x, lay.headerY, st.Bold(true).Render(pad(label, c.w)))
	}
	if len(m.shown) > 0 {
		return
	}
	switch {
	case m.search.Value() != "":
		m.drawEmpty(f, lay, "No project matches \""+text.Sanitize(m.search.Value())+"\"", "Press esc to clear the search")
	case m.snap.ProjectsErr != nil:
		m.drawEmpty(f, lay, "Could not load projects", errMessage(m.snap.ProjectsErr), "Press r to try again")
	default:
		m.drawEmpty(f, lay, "No projects yet", "Press a to add a Unity project folder")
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
		segs = append(segs, ui.Seg{X: 2, Text: "\u2605", Style: star})
	}
	segs = append(segs, ui.Seg{X: cols.title.x, Text: text.Truncate(text.Sanitize(p.DisplayTitle()), cols.title.w), Style: title})
	if cols.modified.w == 0 && (p.Missing || p.Running) {
		ver, version = last, lastStyle
	}
	segs = append(segs, ui.Seg{X: cols.version.x, Text: text.Truncate(ver, cols.version.w), Style: version})
	if cols.pipeline.w > 0 {
		segs = append(segs, ui.Seg{X: cols.pipeline.x, Text: text.Truncate(text.Sanitize(core.PipelineName(p.RenderPipeline)), cols.pipeline.w), Style: second})
	}
	if cols.modified.w > 0 {
		x := cols.modified.x + cols.modified.w - text.Width(last)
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

func (m Model) drawEditors(f *ui.Frame, lay layout) {
	t := m.theme
	const versionX, modulesX = 4, 28
	countX := lay.listW - 1 - len("Projects")
	h := t.Muted(ui.None).Bold(true)
	head := []ui.Seg{{X: versionX, Text: "Version", Style: h}}
	wide := countX-modulesX >= 12
	if wide {
		head = append(head, ui.Seg{X: modulesX, Text: "Modules", Style: h})
	}
	head = append(head, ui.Seg{X: countX, Text: "Projects", Style: h})
	m.drawList(f, lay, head, m.editors, len(m.snap.Editors), func(i int) {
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
		segs := []ui.Seg{{X: versionX, Text: version, Style: base}}
		if s := editorState(e); s != "" {
			segs = append(segs, ui.Seg{X: versionX + text.Width(version) + 2, Text: s, Style: state})
		}
		if wide {
			segs = append(segs, ui.Seg{X: modulesX, Text: text.Truncate(text.Sanitize(core.ModuleNames(e)), countX-modulesX-2), Style: second})
		}
		n := strconv.Itoa(len(m.projectsUsing(e.Version)))
		segs = append(segs, ui.Seg{X: lay.listW - 1 - len(n), Text: n, Style: second})
		f.Zone("editor:"+strconv.Itoa(i), 0, lay.rowsY+i-m.editors.off, ui.Line(lay.listW, base, segs...))
	})
	if len(m.snap.Editors) > 0 {
		return
	}
	if m.snap.EditorsErr != nil {
		m.drawEmpty(f, lay, "Could not load editors", errMessage(m.snap.EditorsErr), "Press r to try again")
		return
	}
	m.drawEmpty(f, lay, "No Unity editors installed", "Install one from Unity Hub, then press r")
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

func (m Model) drawFooter(f *ui.Frame) {
	t, y := m.theme, m.h-1
	f.Put(0, y, t.Text(t.Surface).Render(strings.Repeat(" ", m.w)))

	msg, st := "", t.Text(t.Surface)
	switch {
	case m.working != "":
		msg = m.spin.View() + " " + m.working
	case m.notice != nil && m.notice.failed:
		msg, st = m.notice.text, t.Tone(t.Danger, t.Surface)
	case m.notice != nil:
		msg = m.notice.text
	}
	right := m.w - 2
	if msg != "" {
		msg = text.Truncate(text.Sanitize(msg), m.w-4)
		right -= text.Width(msg)
		f.Put(right, y, st.Render(msg))
		right -= 3
	}
	x := 2
	for _, h := range m.hints() {
		s := t.Strong(t.Surface).Render(h.key) + t.Muted(t.Surface).Render(" "+h.label)
		if x+text.Width(s) > right {
			break
		}
		zone := ""
		if h.id != "" {
			zone = "cmd:" + h.id
		}
		f.Zone(zone, x, y, s)
		x += text.Width(s) + 3
	}
}

type hint struct{ id, key, label string }

// hints are the few keys worth knowing here. Everything else is in the menu,
// next to its key.
func (m Model) hints() []hint {
	enter := "launch"
	if p, ok := m.selectedProject(); ok {
		enter = m.enterHint(p)
	}
	of := func(ids ...string) (out []hint) {
		for _, id := range ids {
			c := lookup(id)
			out = append(out, hint{id, c.shown(), c.hint})
		}
		return out
	}
	switch {
	case m.focus == focusSearch && len(m.shown) == 0:
		return []hint{{"", "esc", "clear"}}
	case m.focus == focusSearch:
		return []hint{{"", "enter", enter}, {"", "up/down", "select"}, {"", "esc", "clear"}}
	case m.tab == tabProjects && len(m.shown) == 0:
		return of(cmdSearch, cmdHelp, cmdQuit)
	case m.focus == focusEditorProjects:
		return append([]hint{{"", "enter", "go to project"}, {"", "esc", "back"}}, of(cmdHelp, cmdQuit)...)
	case m.tab == tabEditors && m.layout().editorProjectRows() > 0:
		return append([]hint{{"", "enter", "choose project"}}, of(cmdSwitch, cmdHelp, cmdQuit)...)
	case m.tab == tabEditors:
		return of(cmdSwitch, cmdHelp, cmdQuit)
	}
	return append([]hint{{cmdLaunch, "enter", enter}}, of(cmdSearch, cmdMenu, cmdHelp, cmdQuit)...)
}
