package tui

import (
	"strconv"
	"strings"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/text"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

// drawDetails shows what the selected row has no room for, and what can be
// done with it.
func (m Model) drawDetails(f *ui.Frame, lay layout) {
	if !lay.Side && !lay.Below {
		return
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

// drawHeading draws a title and the path under it, and returns the next row.
// Below the list the selected row right above already is the title.
func (m Model) drawHeading(f *ui.Frame, lay layout, title, path string) int {
	t, d, y := m.theme, lay.Detail, lay.Detail.Min.Y
	if lay.Side {
		f.Put(d.Min.X, y, t.Strong(ui.None).Render(ui.Truncate(text.Sanitize(title), d.Dx())))
		y++
	}
	path = ui.TruncateStart(text.Sanitize(text.CompactHome(path, m.cfg.home)), d.Dx())
	f.Put(d.Min.X, y, t.Muted(ui.None).Render(path))
	if lay.Side {
		y++
	}
	return y + 1
}

func (m Model) drawProjectDetails(f *ui.Frame, lay layout, p core.Project) {
	t, d := m.theme, lay.Detail
	y := m.drawHeading(f, lay, p.DisplayTitle(), p.Path)
	repo := p.RepositoryName
	if repo != "" && p.OrganizationName != "" {
		repo = p.OrganizationName + "/" + repo
	}
	free := f.Facts(t, d.Min.X, y, d.Dx(), d.Max.Y,
		ui.Fact{Label: "Target platform", Value: text.Sanitize(core.PlatformName(p.BuildTarget))},
		ui.Fact{Label: "Repository", Value: text.Sanitize(repo)},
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
	x := f.Button(t, d.Min.X, y, "cmd:"+cmdLaunch, m.launchLabel(p), kind(!p.Missing && !m.isStarting(p), primary)) + 1
	x = f.Button(t, x, y, "cmd:"+cmdFolder, lookup(cmdFolder).label, kind(!p.Missing, ui.Secondary)) + 1
	f.Button(t, x, y, "cmd:"+cmdSolution, lookup(cmdSolution).label, kind(p.HasSolution, ui.Secondary))
	if lay.Side {
		y += 2
	} else {
		y = free // there is a spare line above the buttons
	}
	limit := 1
	if lay.Side {
		limit = 2
	}
	say := func(s string, st func(string) string) {
		for i, line := range wrap(s, d.Dx(), limit) {
			f.Put(d.Min.X, y+i, st(line))
		}
	}
	switch {
	case p.Missing:
		say("Project folder not found.", func(s string) string { return t.Tone(t.Danger, ui.None).Render(s) })
	case p.Running && lay.Side:
		f.Button(t, d.Min.X, y, "cmd:"+cmdClose, lookup(cmdClose).label, ui.Secondary)
	case m.snap.EditorMissing(p):
		say("Unity "+text.Sanitize(p.Version)+" is not installed.", func(s string) string { return t.Tone(t.Warning, ui.None).Render(s) })
	}
}

func (m Model) drawEditorDetails(f *ui.Frame, lay layout, e core.Editor) {
	t, d := m.theme, lay.Detail
	using := m.projectsUsing(e.Version)
	y := m.drawHeading(f, lay, core.EditorName(e), editorFolder(e.Location))
	var fields []ui.Fact
	if m.mixedArch() {
		fields = append(fields, ui.Fact{Label: "Architecture", Value: text.Sanitize(archName(e.Architecture))})
	}
	if !lay.Side {
		names := make([]string, len(using))
		for i, p := range using {
			names[i] = p.DisplayTitle()
		}
		f.Facts(t, d.Min.X, y, d.Dx(), d.Max.Y, append(fields, ui.Fact{Label: "Projects", Value: text.Sanitize(strings.Join(names, ", "))})...)
		return
	}
	f.Facts(t, d.Min.X, y, d.Dx(), d.Max.Y, fields...)
	y = d.Min.Y + lay.usingAt - 2
	if len(using) == 0 {
		f.Put(d.Min.X, y, t.Muted(ui.None).Render("No projects use this version"))
		return
	}
	// The same table as the Projects tab, with one cell of overhang on each
	// side so that the text stays on the text column.
	x, w := d.Min.X-1, min(d.Dx(), 56)+2
	cols := ui.NewColumns(w)
	modified := cols.Take(len("Modified"))
	project := ui.Span{X: 1, W: modified.X - 5}
	ui.Table{
		X: x, Y: y, W: w, Rows: lay.editorProjectRows(),
		Cols: []ui.Column{
			{Span: project, Title: "Project"},
			{Span: modified, Title: "Modified", Right: true},
		},
		Off: m.editorProjects.off, N: len(using),
	}.Draw(f, t, func(i, y int) {
		st := t.Text(ui.None)
		last, lastStyle := m.lastCell(using[i])
		if i == m.editorProjects.sel && m.focus == focusEditorProjects {
			st = t.Selected(m.listActive())
			lastStyle = st
		}
		f.Zone("using:"+strconv.Itoa(i), x, y, ui.Line(w, st,
			ui.Seg{X: project.X, Text: ui.Truncate(text.Sanitize(using[i].DisplayTitle()), project.W), Style: st},
			ui.Seg{X: modified.X + modified.W - ui.Width(last), Text: last, Style: lastStyle}))
	})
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
		case ui.Width(line)+1+ui.Width(word) <= w:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	lines = append(lines, line)
	for i := range lines {
		lines[i] = ui.Truncate(lines[i], w)
	}
	return lines[:min(len(lines), limit)]
}
