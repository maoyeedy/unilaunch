package tui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/text"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

// dialog is a box over the screen that takes all input until it closes.
type dialog interface {
	draw(f *ui.Frame, m Model)
	key(m *Model, msg tea.KeyPressMsg) tea.Cmd
	click(m *Model, part string, double bool) tea.Cmd
}

// --- remove ------------------------------------------------------------------

type removeDialog struct {
	project core.Project
	confirm ui.Confirm
}

func newRemoveDialog(p core.Project) *removeDialog {
	title := "Remove " + ui.Truncate(text.Sanitize(p.DisplayTitle()), 30) + " from Hub?"
	body := []string{"The project files stay on your disk.", "Its star and tags in Hub are lost."}
	if p.Missing {
		body = []string{"Its folder was moved, deleted, or is on a drive", "that is not connected.", "Its star and tags in Hub are lost."}
	}
	return &removeDialog{
		project: p,
		confirm: ui.Confirm{Title: title, Lines: body, Action: "Remove"},
	}
}

func (d *removeDialog) draw(f *ui.Frame, m Model) {
	d.confirm.Draw(f, m.theme)
}

func (d *removeDialog) key(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	return d.answer(m, d.confirm.Key(msg.String()))
}

func (d *removeDialog) click(m *Model, part string, _ bool) tea.Cmd {
	return d.answer(m, d.confirm.Click("dialog:"+part))
}

func (d *removeDialog) answer(m *Model, a ui.Answer) tea.Cmd {
	if a == ui.Undecided {
		return nil
	}
	m.dialog = nil
	if a == ui.No {
		return nil
	}
	return m.remove(d.project)
}

// --- help --------------------------------------------------------------------

type helpDialog struct{}

func (helpDialog) draw(f *ui.Frame, m Model) {
	shortcuts := func(ids ...string) []ui.Hint {
		out := make([]ui.Hint, len(ids))
		for i, id := range ids {
			c := lookup(id)
			out[i] = ui.Hint{Key: c.shown(), Word: strings.TrimSuffix(c.label, "...")}
		}
		return out
	}
	f.Help(m.theme, [][]ui.Hint{
		shortcuts(cmdLaunch, cmdFolder, cmdSolution, cmdFavorite, cmdRemove, cmdMenu),
		shortcuts(cmdSwitch, cmdSearch, cmdAdd, cmdRefresh, cmdDetails, cmdQuit),
	}, "Double-click launches a project.", "Right-click shows more actions.", "Click a column title to sort.")
}

func (helpDialog) key(m *Model, _ tea.KeyPressMsg) tea.Cmd {
	m.dialog = nil
	return nil
}

func (helpDialog) click(m *Model, _ string, _ bool) tea.Cmd {
	m.dialog = nil
	return nil
}

// --- add ---------------------------------------------------------------------

type addFocus int

const (
	addPath addFocus = iota
	addList
	addSubmit
	addCancel
)

type addRow struct {
	name, path string
	unity      bool
}

// addDialog picks a project folder by typing, pasting or browsing. The disk is
// read in the background: a network folder can take seconds to answer.
type addDialog struct {
	input textinput.Model
	dir   string // folder whose contents are listed
	rows  []addRow
	list  cursor
	focus addFocus

	folder   folderState // what is known about the typed path
	checking bool        // folder is not known yet
	loading  bool        // rows are about to be replaced
	pathSeq  int
	listSeq  int
	after    func(*Model) tea.Cmd // what Enter asked for before folder was known
}

type folderState struct {
	exists, unity bool
	version       string
}

// folderMsg carries what was read from disk. An answer that is no longer
// wanted has an old sequence number.
type folderMsg struct {
	dialog  *addDialog
	pathSeq int
	folder  folderState
	listSeq int // 0 when only the typed path was checked
	dir     string
	rows    []addRow
	sel     int
	path    string // the selected row's
}

func (m *Model) openAdd() tea.Cmd {
	d := &addDialog{input: ui.NewInput("Type or paste a folder path")}
	m.theme.StyleInput(&d.input)
	m.dialog = d
	d.setFocus(addList)
	return d.browse(filepath.Join(m.cfg.home, "UnityProjects"), m.cfg.home)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return path != "" && err == nil && info.IsDir()
}

func inspect(path string) folderState {
	s := folderState{exists: isDir(path)}
	if s.exists && core.IsUnityProject(path) {
		s.unity = true
		s.version, _ = core.ProjectVersion(path)
	}
	return s
}

func (d *addDialog) path() string {
	return strings.Trim(strings.TrimSpace(d.input.Value()), "\"")
}

// check looks at the typed folder.
func (d *addDialog) check() tea.Cmd {
	d.pathSeq++
	d.checking, d.after = true, nil
	msg, path := folderMsg{dialog: d, pathSeq: d.pathSeq}, d.path()
	return func() tea.Msg {
		msg.folder = inspect(path)
		return msg
	}
}

func (d *addDialog) setPath(path string) tea.Cmd {
	d.input.SetValue(path)
	d.input.CursorEnd()
	return d.check()
}

// browse lists dir, or fallback when dir is not there. It selects the folder it
// came from, else the first one, unless something is typed in the meantime.
func (d *addDialog) browse(dir, fallback string) tea.Cmd {
	d.pathSeq++
	d.listSeq++
	d.checking, d.loading, d.after = true, true, nil
	msg := folderMsg{dialog: d, pathSeq: d.pathSeq, listSeq: d.listSeq}
	from := core.NormalizePathKey(d.dir)
	return func() tea.Msg {
		if fallback != "" && !isDir(dir) {
			dir = fallback
		}
		parent, entries := core.ListSubfolders(dir)
		msg.dir, msg.path = dir, dir
		if parent != "" {
			msg.rows = append(msg.rows, addRow{name: "..", path: parent})
		}
		for _, e := range entries {
			if msg.path == dir || core.NormalizePathKey(e.Path) == from {
				msg.sel, msg.path = len(msg.rows), e.Path
			}
			msg.rows = append(msg.rows, addRow{e.Name, e.Path, e.IsUnity})
		}
		msg.folder = inspect(msg.path)
		return msg
	}
}

// arrived takes what was read from disk.
func (d *addDialog) arrived(m *Model, msg folderMsg) tea.Cmd {
	if msg.listSeq != 0 && msg.listSeq == d.listSeq {
		d.loading = false
		d.dir, d.rows, d.list = msg.dir, msg.rows, cursor{sel: msg.sel}
		d.list.fit(len(d.rows), d.visible(m.h))
	}
	if msg.pathSeq != d.pathSeq {
		return nil
	}
	if msg.listSeq != 0 {
		d.input.SetValue(msg.path)
		d.input.CursorEnd()
	}
	d.folder, d.checking = msg.folder, false
	if after := d.after; after != nil {
		d.after = nil
		return after(m)
	}
	return nil
}

// whenChecked runs f once the typed folder is known. The next key press or
// click cancels it.
func (d *addDialog) whenChecked(m *Model, f func(*Model) tea.Cmd) tea.Cmd {
	if d.checking {
		d.after = f
		return nil
	}
	return f(m)
}

func (d *addDialog) setFocus(f addFocus) tea.Cmd {
	d.focus = f
	if f == addPath {
		return d.input.Focus()
	}
	d.input.Blur()
	return nil
}

// enterList moves to the list, showing the typed folder's contents first.
func (d *addDialog) enterList(m *Model) tea.Cmd {
	d.setFocus(addList)
	return d.whenChecked(m, func(*Model) tea.Cmd {
		if d.folder.exists && !d.listed() && core.NormalizePathKey(d.path()) != core.NormalizePathKey(d.dir) {
			return d.browse(d.path(), "")
		}
		return nil
	})
}

// listed reports whether the typed path is the selected row's.
func (d *addDialog) listed() bool {
	return d.list.sel < len(d.rows) && d.rows[d.list.sel].path == d.path()
}

// paste puts a pasted path in the field, wherever the focus is.
func (d *addDialog) paste(msg tea.PasteMsg) tea.Cmd {
	if d.focus == addPath {
		return d.edit(msg)
	}
	d.input.SetValue("")
	return tea.Batch(d.setFocus(addPath), d.edit(msg))
}

func (d *addDialog) edit(msg tea.Msg) tea.Cmd {
	if d.focus != addPath {
		return nil
	}
	before := d.input.Value()
	var cmd tea.Cmd
	d.input, cmd = d.input.Update(msg)
	if d.input.Value() != before {
		return tea.Batch(cmd, d.check())
	}
	return cmd
}
func unityProject(version string) string {
	if version == "" {
		return "Unity project"
	}
	return "Unity project, editor version " + text.Sanitize(version)
}

func (d *addDialog) height(screenH int) int { return min(18, screenH-6) }
func (d *addDialog) visible(screenH int) int {
	return max(1, d.height(screenH)-5)
}

func (d *addDialog) draw(f *ui.Frame, m Model) {
	t := m.theme
	in := f.Panel(t, "Add project", min(72, f.PanelWidth()), d.height(m.h))
	w := in.Dx()
	f.Search(t, in.Min.X, in.Min.Y, w, "dialog:path", ">", "", d.input, d.focus == addPath)

	msg, st := "Not a Unity project. Choose one below.", t.Muted(ui.None)
	switch {
	case d.checking:
		msg = "Looking for the folder..."
	case !d.folder.exists:
		msg, st = "Folder not found", t.Tone(t.Danger, ui.None)
	case d.folder.unity:
		msg, st = unityProject(d.folder.version), t.Tone(t.Success, ui.None)
	}
	f.Put(in.Min.X, in.Min.Y+1, st.Render(ui.Truncate(msg, w)))

	top := in.Min.Y + 3
	maxOff := max(0, len(d.rows)-d.visible(m.h))
	if d.list.off > maxOff {
		d.list.off = maxOff
	}
	for i := d.list.off; i < min(len(d.rows), d.list.off+d.visible(m.h)); i++ {
		row, base := d.rows[i], t.Text(ui.None)
		tag := t.Tag()
		if i == d.list.sel && d.focus == addList {
			base = t.Selected(true)
			tag = base
		}
		segs := []ui.Seg{{X: 1, Text: ui.Truncate(text.Sanitize(row.name), w-18), Style: base}}
		if row.unity {
			segs = append(segs, ui.Seg{X: w - 15, Text: " Unity project ", Style: tag})
		}
		f.Zone("dialog:"+strconv.Itoa(i), in.Min.X, top+i-d.list.off, ui.Line(w, base, segs...))
	}

	add, cancel := ui.Primary, ui.Secondary
	switch {
	case d.focus == addCancel:
		add, cancel = ui.Secondary, ui.Primary
	case d.checking || !d.folder.unity:
		add = ui.Disabled
	}
	x := f.Button(t, in.Min.X, in.Max.Y-1, "dialog:add", "Add", add)
	f.Button(t, x+1, in.Max.Y-1, "dialog:cancel", "Cancel", cancel)
}

func (d *addDialog) key(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	d.after = nil
	k := msg.String()
	switch k {
	case "esc":
		m.dialog = nil
		return nil
	case "tab", "shift+tab":
		next := (d.focus + 1) % (addCancel + 1)
		if k == "shift+tab" {
			next = (d.focus + addCancel) % (addCancel + 1)
		}
		if next == addList {
			return d.enterList(m)
		}
		return d.setFocus(next)
	}
	switch d.focus {
	case addPath:
		switch k {
		case "enter":
			return d.whenChecked(m, func(m *Model) tea.Cmd {
				if d.folder.exists && !d.folder.unity {
					d.setFocus(addList)
					return d.browse(d.path(), "")
				}
				return d.submit(m)
			})
		case "down":
			return d.enterList(m)
		}
		return d.edit(msg)
	case addList:
		if d.loading {
			return nil
		}
		if n, ok := step(k, len(d.rows), d.visible(m.h)); ok {
			if n < 0 && d.list.sel == 0 {
				return d.setFocus(addPath)
			}
			return d.pick(d.list.sel+n, m.h)
		}
		switch k {
		case "enter", "right":
			return d.open(m)
		case "left", "backspace":
			if len(d.rows) > 0 && d.rows[0].name == ".." {
				return d.browse(d.rows[0].path, "")
			}
		}
	case addSubmit, addCancel:
		switch k {
		case "enter":
			if d.focus == addCancel {
				m.dialog = nil
				return nil
			}
			return d.whenChecked(m, d.submit)
		case "left", "right":
			return d.setFocus(addSubmit + addCancel - d.focus)
		}
	}
	return nil
}

func (d *addDialog) pick(i, screenH int) tea.Cmd {
	d.list.sel = i
	d.list.fit(len(d.rows), d.visible(screenH))
	if len(d.rows) == 0 {
		return nil
	}
	return d.setPath(d.rows[d.list.sel].path)
}

// open adds the selected folder when it is a project and looks inside it when
// it is not.
func (d *addDialog) open(m *Model) tea.Cmd {
	if d.loading || d.list.sel >= len(d.rows) {
		return nil
	}
	row := d.rows[d.list.sel]
	if row.unity {
		return d.add(m, row.path)
	}
	return d.browse(row.path, "")
}

func (d *addDialog) submit(m *Model) tea.Cmd {
	if !d.folder.unity {
		return nil
	}
	return d.add(m, d.path())
}

func (d *addDialog) add(m *Model, path string) tea.Cmd {
	if m.working != "" {
		return nil
	}
	m.dialog = nil
	return m.add(path)
}

func (d *addDialog) click(m *Model, part string, double bool) tea.Cmd {
	d.after = nil
	switch part {
	case "":
	case "path":
		return d.setFocus(addPath)
	case "cancel":
		m.dialog = nil
	case "add":
		return d.whenChecked(m, d.submit)
	default:
		if d.loading {
			return nil
		}
		cmd := d.pick(atoi(part), m.h)
		d.setFocus(addList)
		if double {
			return d.open(m)
		}
		return cmd
	}
	return nil
}

// wheel scrolls the list. The field follows the selection only while the list
// has the focus, so it never overwrites what is being typed.
func (d *addDialog) wheel(n, screenH int) tea.Cmd {
	before := d.list.sel
	d.list.scroll(n, len(d.rows), d.visible(screenH))
	if d.focus == addList && !d.loading && d.list.sel != before {
		return d.pick(d.list.sel, screenH)
	}
	return nil
}
