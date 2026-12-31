package tui

import (
	"context"
	"errors"
	"io"

	tea "charm.land/bubbletea/v2"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/text"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

const (
	pickRows  = 8
	pickWidth = 96
)

// picker chooses one project in a few lines under the prompt. It ends with the
// choice and leaves nothing behind. Search, order and rows are the launcher's.
type picker struct {
	Model
	chosen bool
	done   bool
}

// Pick asks which project is meant, starting with a search for query. It draws
// on w, and ok is false when the user cancels.
func Pick(ctx context.Context, w io.Writer, snap core.Snapshot, query string) (p core.Project, ok bool, err error) {
	cfg := modelConfig{colors: ui.DetectColors(), query: query}
	opts := append(cfg.colors.Options(), tea.WithOutput(w))
	final, err := tea.NewProgram(newPicker(ctx, snap, cfg), opts...).Run()
	if err != nil && !errors.Is(err, tea.ErrInterrupted) {
		return core.Project{}, false, err
	}
	if m, isPicker := final.(picker); isPicker && m.chosen {
		p, ok = m.selectedProject()
	}
	return p, ok, nil
}

func newPicker(ctx context.Context, snap core.Snapshot, cfg modelConfig) picker {
	m := picker{Model: newModel(ctx, nil, nil, snap, cfg)}
	m.search.SetValue(cfg.query)
	m.search.CursorEnd()
	m.setFocus(focusSearch)
	m.shown = nil
	m.rebuild("")
	return m
}

func (m picker) rows() int { return clamp(m.h-3, 1, pickRows) }

// Update handles one message.
func (m picker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.PasteMsg:
		cmd = m.typeSearch(tea.PasteMsg{Content: text.PasteLine(msg.Content)})
	case tea.InterruptMsg:
		return m.end(false)
	case tea.KeyPressMsg:
		switch k := msg.String(); k {
		case "esc", "ctrl+c", "ctrl+q":
			return m.end(false)
		case "enter":
			if p, ok := m.selectedProject(); ok && !p.Missing {
				return m.end(true)
			}
		case "up", "down", "pgup", "pgdown":
			d, _ := step(k, len(m.shown), m.rows())
			m.projects.sel += d
		default:
			cmd = m.typeSearch(msg)
		}
	default:
		if m.cfg.colors.Handle(msg) {
			m.applyTheme()
		}
	}
	m.projects.fit(len(m.shown), m.rows())
	return m, cmd
}

func (m picker) end(chosen bool) (tea.Model, tea.Cmd) {
	m.chosen, m.done = chosen, true
	return m, tea.Quit
}

// View renders the current frame, and nothing at the end.
func (m picker) View() tea.View {
	if m.done || m.w <= 0 || m.h <= 0 || !m.cfg.colors.Ready() {
		return tea.View{}
	}
	f := m.frame()
	v := tea.NewView(f.String())
	v.Cursor = f.Cursor
	return v
}

func (m picker) frame() *ui.Frame {
	t, w := m.theme, min(m.w, pickWidth)
	n := min(len(m.shown), m.rows())
	f := ui.NewFrame(w, max(1, n)+2)

	note := ui.Count(len(m.shown), len(m.snap.Projects))
	f.Search(t, 1, 0, w-2, "", "/", note, m.search, true)

	cols := columnsFor(w)
	for i := range n {
		f.Put(0, 1+i, m.projectRow(m.projects.off+i, cols, w))
	}
	enter := ""
	if p, ok := m.selectedProject(); !ok {
		f.Empty(t, 0, 0, w, "No project matches")
	} else if !p.Missing {
		enter = m.enterHint(p)
	}
	f.Footer(t, []ui.Hint{{Key: "enter", Word: enter}, {Key: "esc", Word: "cancel"}}, "", false)
	return f
}
