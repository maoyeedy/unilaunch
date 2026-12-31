package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/text"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

// Update handles one message.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.handle(msg)
	return m, cmd
}

func (m *Model) handle(msg tea.Msg) tea.Cmd {
	if m.cfg.colors.Handle(msg) {
		m.applyTheme()
		return nil
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.menu = nil
		m.fit()
	case tea.InterruptMsg:
		return m.quit()
	case noticeExpireMsg:
		if msg.seq == m.noticeSeq {
			m.notice = nil
		}
	case spinner.TickMsg:
		if m.working == "" {
			return nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return cmd
	case watchMsg:
		return m.check()
	case runningMsg:
		return m.checkRunning(msg)
	case tea.FocusMsg:
		return m.returned()
	case workspaceMsg:
		if msg.seq != m.loadSeq {
			return nil // something newer happened since it was asked for
		}
		return m.applyWorkspace(msg.snap, msg.silent)
	case folderMsg:
		if d, ok := m.dialog.(*addDialog); ok && d == msg.dialog {
			return d.arrived(m, msg)
		}
	case doneMsg:
		return m.finish(msg)
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	case tea.PasteMsg:
		return m.handlePaste(msg)
	case tea.MouseClickMsg:
		return m.handleClick(msg)
	case tea.MouseWheelMsg:
		return m.handleWheel(msg)
	case tea.MouseMotionMsg:
		m.handleHover(msg.X, msg.Y)
	}
	return nil
}

func (m *Model) quit() tea.Cmd {
	if m.cancel != nil {
		m.cancel()
	}
	return tea.Quit
}

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	switch {
	case k == "ctrl+c", k == "ctrl+q":
		return m.quit()
	case m.layout().TooSmall:
		if k == "q" {
			return m.quit()
		}
		return nil
	case m.menu != nil:
		return m.menuKey(msg)
	case m.dialog != nil:
		return m.dialog.key(m, msg)
	case m.focus == focusSearch:
		return m.searchKey(msg)
	}
	if c, n, rows := m.activeList(); true {
		if d, ok := step(k, n, rows); ok {
			m.moveIn(c, d, n, rows)
			return nil
		}
	}
	if k == "esc" {
		m.back()
		return nil
	}
	for _, c := range commands {
		if key.Matches(msg, c.keys) {
			return m.run(c.id)
		}
	}
	return nil
}

// moveIn moves a list's selection. A new editor starts its project list over.
func (m *Model) moveIn(c *cursor, d, n, rows int) {
	before := m.editors.sel
	c.move(d, n, rows)
	if m.editors.sel != before {
		m.editorProjects = cursor{}
	}
}

// back undoes one step: leave the editor's project list, then the search.
func (m *Model) back() {
	switch {
	case m.focus == focusEditorProjects:
		m.setFocus(focusList)
	case m.tab == tabProjects:
		m.clearSearch()
	}
}

func (m *Model) clearSearch() {
	path := m.selectedPath()
	m.search.SetValue("")
	m.setFocus(focusList)
	m.rebuild(path)
}

func (m *Model) searchKey(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	switch k {
	case "esc":
		m.clearSearch()
		return nil
	case "enter":
		if len(m.shown) == 0 {
			return nil
		}
		m.setFocus(focusList)
		return m.run(cmdLaunch)
	case "tab":
		m.setFocus(focusList)
		return nil
	case "up", "down", "pgup", "pgdown":
		rows := m.layout().Rows
		d, _ := step(k, len(m.shown), rows)
		m.projects.move(d, len(m.shown), rows)
		return nil
	}
	return m.typeSearch(msg)
}

func (m *Model) typeSearch(msg tea.Msg) tea.Cmd {
	before := m.search.Value()
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)
	if m.search.Value() != before {
		// The best match is the first row, so typing then Enter launches it.
		m.projects = cursor{}
		m.shown = nil
		m.rebuild("")
	}
	return cmd
}

func (m *Model) handlePaste(msg tea.PasteMsg) tea.Cmd {
	line := tea.PasteMsg{Content: text.PasteLine(msg.Content)}
	if line.Content == "" || m.layout().TooSmall || m.menu != nil {
		return nil
	}
	if d, ok := m.dialog.(*addDialog); ok {
		return d.paste(line)
	}
	if m.dialog == nil && m.focus == focusSearch {
		return m.typeSearch(line)
	}
	return nil
}

// run performs a command, however it was asked for.
func (m *Model) run(id string) tea.Cmd {
	c := lookup(id)
	if c.project && m.tab == tabEditors {
		if id == cmdLaunch {
			m.enterEditor()
		}
		return nil
	}
	p, ok := m.selectedProject()
	if c.project && !ok {
		return nil
	}
	switch id {
	case cmdLaunch:
		return m.launch(p)
	case cmdSolution:
		return m.openSolution(p)
	case cmdFolder:
		return m.openFolder(p)
	case cmdFavorite:
		return m.toggleFavorite(p)
	case cmdClose:
		return m.closeEditor(p)
	case cmdRemove:
		if m.working == "" {
			m.dialog = newRemoveDialog(p)
		}
	case cmdMenu:
		m.openMenu(p, 4)
	case cmdSearch:
		m.tab = tabProjects
		m.setFocus(focusSearch)
	case cmdAdd:
		return m.openAdd()
	case cmdRefresh:
		return m.refresh()
	case cmdSwitch:
		m.showTab(1 - m.tab)
	case cmdProjects:
		m.showTab(tabProjects)
	case cmdEditors:
		m.showTab(tabEditors)
	case cmdDetails:
		m.hideDetails = !m.hideDetails
		m.fit()
	case cmdHelp:
		m.dialog = helpDialog{}
	case cmdQuit:
		return m.quit()
	}
	return nil
}

// enterEditor steps into the selected editor's project list, then from there
// to the project itself.
func (m *Model) enterEditor() {
	using := m.editorProjectList()
	if len(using) == 0 || m.layout().editorProjectRows() == 0 {
		return
	}
	if m.focus != focusEditorProjects {
		m.editorProjects = cursor{}
		m.setFocus(focusEditorProjects)
		return
	}
	path := using[m.editorProjects.sel].Path
	m.showTab(tabProjects)
	if indexOfPath(m.shown, path) < 0 {
		m.search.SetValue("")
	}
	m.rebuild(path)
}

func (m *Model) openMenu(p core.Project, x int) {
	lay := m.layout()
	y := lay.RowsY + m.projects.sel - m.projects.off
	m.menu, m.menuX = ui.NewMenu(m.menuItems(p), x, y, m.w, m.h), x
}

func (m *Model) menuKey(msg tea.KeyPressMsg) tea.Cmd {
	switch k := msg.String(); k {
	case "esc", "left", "q", "m":
		m.menu = nil
	case "up", "k":
		m.menu.Move(-1)
	case "down", "j":
		m.menu.Move(1)
	case "enter", "space":
		return m.pickMenu(m.menu.Selected())
	default:
		for _, c := range commands {
			if key.Matches(msg, c.keys) && m.menu.Select(c.id) {
				return m.pickMenu(c.id)
			}
		}
	}
	return nil
}

func (m *Model) pickMenu(id string) tea.Cmd {
	if id == "" || !m.menu.Select(id) {
		return nil
	}
	m.menu = nil
	return m.run(id)
}

func (m *Model) handleClick(msg tea.MouseClickMsg) tea.Cmd {
	if m.layout().TooSmall {
		return nil
	}
	zone := m.frame().Hit(msg.X, msg.Y)
	kind, arg, _ := strings.Cut(zone, ":")
	if i := atoi(arg); kind == "project" && i >= 0 && i < len(m.shown) {
		// The row can hold another project by the second press.
		zone = "project:" + m.shown[i].Path
	}
	double := false
	if msg.Button == tea.MouseLeft {
		var ok bool
		if double, ok = m.clicks.Press(zone, msg.X, msg.Y, m.cfg.now()); !ok {
			return nil
		}
	}
	if m.menu != nil {
		switch kind {
		case "menu":
			return m.pickMenu(arg)
		}
		m.menu = nil
		if msg.Button != tea.MouseRight {
			return nil
		}
		// A right click elsewhere moves the menu there.
		kind, arg, _ = strings.Cut(m.frame().Hit(msg.X, msg.Y), ":")
	}
	if m.dialog != nil {
		if msg.Button != tea.MouseLeft {
			return nil
		}
		return m.dialog.click(m, arg, double)
	}
	switch {
	case msg.Button == tea.MouseLeft:
		return m.leftClick(kind, arg, double)
	case msg.Button == tea.MouseRight && kind == "project":
		m.projects.sel = atoi(arg)
		m.setFocus(focusList)
		if p, ok := m.selectedProject(); ok {
			m.openMenu(p, msg.X)
		}
	}
	return nil
}

func (m *Model) leftClick(kind, arg string, double bool) tea.Cmd {
	switch kind {
	case "cmd":
		return m.run(arg)
	case "sort":
		m.sortBy(sortColumn(atoi(arg)))
	case "project":
		m.projects.sel = atoi(arg)
		m.setFocus(focusList)
		if double {
			return m.run(cmdLaunch)
		}
	case "editor":
		if i := atoi(arg); i != m.editors.sel {
			m.editors.sel = i
			m.editorProjects = cursor{}
		}
		m.setFocus(focusList)
		if double {
			m.enterEditor()
		}
	case "using":
		m.setFocus(focusEditorProjects)
		m.editorProjects.sel = atoi(arg)
		if double {
			m.enterEditor()
		}
	}
	return nil
}

func (m *Model) sortBy(col core.SortColumn) {
	if m.sortCol == col {
		m.sortDesc = !m.sortDesc
	} else {
		m.sortCol, m.sortDesc = col, col == core.SortRecent
	}
	m.rebuild("")
}

const wheelRows = 3

func (m *Model) handleWheel(msg tea.MouseWheelMsg) tea.Cmd {
	d := wheelRows
	switch msg.Button {
	case tea.MouseWheelUp:
		d = -wheelRows
	case tea.MouseWheelDown:
	default:
		return nil
	}
	lay := m.layout()
	switch {
	case lay.TooSmall || m.menu != nil:
	case m.dialog != nil:
		if a, ok := m.dialog.(*addDialog); ok {
			return a.wheel(d, m.h)
		}
	case m.tab == tabProjects:
		if !lay.OverDetails(msg.X, msg.Y) {
			m.projects.scroll(d, len(m.shown), lay.Rows)
		}
	case lay.OverDetails(msg.X, msg.Y):
		if rows := lay.editorProjectRows(); rows > 0 {
			m.editorProjects.scroll(d, len(m.editorProjectList()), rows)
		}
	default:
		before := m.editors.sel
		m.editors.scroll(d, len(m.snap.Editors), lay.Rows)
		if m.editors.sel != before {
			m.editorProjects = cursor{}
		}
	}
	return nil
}

func (m *Model) handleHover(x, y int) {
	if m.layout().TooSmall {
		return
	}
	m.hover = m.frame().Hit(x, y)
	if id, ok := strings.CutPrefix(m.hover, "menu:"); ok && m.menu != nil {
		m.menu.Select(id)
	}
}
