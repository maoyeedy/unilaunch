package tui

import (
	"strconv"
	"strings"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/text"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

type field struct{ label, value string }

// drawDetails shows what the selected row has no room for, and what can be
// done with it.
func (m Model) drawDetails(f *ui.Frame, lay layout) {
	if !lay.side && !lay.below {
		return
	}
	if lay.below {
		f.Rule(m.theme, 0, lay.detailY-1, m.w, ui.None)
	}
	if m.tab == tabEditors {
		if e, ok := m.selectedEditor(); ok {
			m.drawEditorDetails(f, lay, e)
		}
		return
	}
	if p, ok := m.selectedProject(); ok {
		m.drawProjectDetails(f, lay, p)
	}
}

func (m Model) drawFields(f *ui.Frame, lay layout, y int, fields ...field) int {
	t, labelW := m.theme, 0
	for _, fd := range fields {
		labelW = max(labelW, text.Width(fd.label)+2)
	}
	for _, fd := range fields {
		value := text.Sanitize(fd.value)
		if value == "" {
			continue
		}
		f.Put(lay.detailX, y, ui.Line(lay.detailW, t.Text(ui.None),
			ui.Seg{X: 0, Text: fd.label, Style: t.Muted(ui.None)},
			ui.Seg{X: labelW, Text: text.Truncate(value, lay.detailW-labelW), Style: t.Text(ui.None)},
		))
		y++
	}
	return y
}

// drawHeading draws a title and the path under it, and returns the next row.
// Below the list the selected row right above already is the title.
func (m Model) drawHeading(f *ui.Frame, lay layout, title, path string) int {
	t, y := m.theme, lay.detailY
	if lay.side {
		f.Put(lay.detailX, y, t.Strong(ui.None).Render(text.Truncate(text.Sanitize(title), lay.detailW)))
		y++
	}
	path = text.TruncateStart(text.Sanitize(text.CompactHome(path, m.cfg.home)), lay.detailW)
	f.Put(lay.detailX, y, t.Muted(ui.None).Render(path))
	if lay.side {
		y++
	}
	return y + 1
}

func (m Model) drawProjectDetails(f *ui.Frame, lay layout, p core.Project) {
	t := m.theme
	y := m.drawHeading(f, lay, p.DisplayTitle(), p.Path)
	repo := p.RepositoryName
	if repo != "" && p.OrganizationName != "" {
		repo = p.OrganizationName + "/" + repo
	}
	free := m.drawFields(f, lay, y,
		field{"Target platform", core.PlatformName(p.BuildTarget)},
		field{"Repository", repo},
	)

	y += 3 // fixed, so the buttons stay put from project to project
	kind := func(enabled bool, k ui.ButtonKind) ui.ButtonKind {
		if enabled {
			return k
		}
		return ui.Disabled
	}
	primary := ui.Primary
	if !m.listActive() {
		primary = ui.Secondary
	}
	x := m.button(f, lay.detailX, y, cmdLaunch, m.launchLabel(p), kind(!p.Missing && !m.isStarting(p), primary)) + 1
	x = m.button(f, x, y, cmdFolder, lookup(cmdFolder).label, kind(!p.Missing, ui.Secondary)) + 1
	m.button(f, x, y, cmdSolution, lookup(cmdSolution).label, kind(p.HasSolution, ui.Secondary))
	if lay.side {
		y += 2
	} else {
		y = free // there is a spare line above the buttons
	}
	limit := 1
	if lay.side {
		limit = 2
	}
	say := func(s string, st func(string) string) {
		for i, line := range wrap(s, lay.detailW, limit) {
			f.Put(lay.detailX, y+i, st(line))
		}
	}
	switch {
	case p.Missing:
		say("Project folder not found.", func(s string) string { return t.Tone(t.Danger, ui.None).Render(s) })
	case p.Running && lay.side:
		m.button(f, lay.detailX, y, cmdClose, lookup(cmdClose).label, ui.Secondary)
	case m.snap.EditorMissing(p):
		say("Unity "+text.Sanitize(p.Version)+" is not installed.", func(s string) string { return t.Tone(t.Warning, ui.None).Render(s) })
	}
}

func (m Model) drawEditorDetails(f *ui.Frame, lay layout, e core.Editor) {
	t := m.theme
	using := m.projectsUsing(e.Version)
	y := m.drawHeading(f, lay, core.EditorName(e), editorFolder(e.Location))
	var fields []field
	if m.mixedArch() {
		fields = append(fields, field{"Architecture", archName(e.Architecture)})
	}
	if !lay.side {
		names := make([]string, len(using))
		for i, p := range using {
			names[i] = p.DisplayTitle()
		}
		m.drawFields(f, lay, y, append(fields, field{"Projects", strings.Join(names, ", ")})...)
		return
	}
	m.drawFields(f, lay, y, fields...)
	y = lay.detailY + lay.usingAt - 2
	if len(using) == 0 {
		f.Put(lay.detailX, y, t.Muted(ui.None).Render("No projects use this version"))
		return
	}
	// The same table as the Projects tab, with one cell of overhang on each
	// side so that the text stays on the text column.
	x, w := lay.detailX-1, min(lay.detailW, 56)+2
	const lastW = 10
	h := t.Muted(ui.None).Bold(true)
	f.Put(x, y, ui.Line(w, t.Text(ui.None),
		ui.Seg{X: 1, Text: "Project", Style: h},
		ui.Seg{X: w - 1 - len("Modified"), Text: "Modified", Style: h}))
	f.Rule(t, x, y+1, w, ui.None)
	for i := m.editorProjects.off; i < min(len(using), m.editorProjects.off+lay.editorProjectRows()); i++ {
		st := t.Text(ui.None)
		last, lastStyle := m.lastCell(using[i])
		if i == m.editorProjects.sel && m.focus == focusEditorProjects {
			st = t.Selected(m.listActive())
			lastStyle = st
		}
		f.Zone("using:"+strconv.Itoa(i), x, y+2+i-m.editorProjects.off, ui.Line(w, st,
			ui.Seg{X: 1, Text: text.Truncate(text.Sanitize(using[i].DisplayTitle()), w-lastW-4), Style: st},
			ui.Seg{X: w - 1 - text.Width(last), Text: last, Style: lastStyle}))
	}
}

// editorFolder is the version's folder; the program inside it is the same for
// every version.
func editorFolder(location string) string {
	s := strings.TrimSuffix(location, ".exe")
	for _, tail := range []string{"Unity", "Editor"} {
		if t := strings.TrimSuffix(s, tail); t != s {
			s = strings.TrimRight(t, `/\`)
		}
	}
	return s
}

// mixedArch reports whether the editors differ in architecture. When all are
// the same it is the computer's own and says nothing.
func (m Model) mixedArch() bool {
	for _, e := range m.snap.Editors {
		if archName(e.Architecture) != archName(m.snap.Editors[0].Architecture) {
			return true
		}
	}
	return false
}

func archName(arch string) string {
	switch strings.ToLower(arch) {
	case "x86_64", "x64":
		return "x64"
	case "arm64":
		return "ARM64"
	}
	return arch
}

// wrap breaks s into at most limit lines of w cells.
func wrap(s string, w, limit int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		switch {
		case line == "":
			line = word
		case text.Width(line)+1+text.Width(word) <= w:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	lines = append(lines, line)
	for i := range lines {
		lines[i] = text.Truncate(lines[i], w)
	}
	return lines[:min(len(lines), limit)]
}
