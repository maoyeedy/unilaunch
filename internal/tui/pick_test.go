package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/maoyeedy/unilaunch/internal/ui"
)

type pickFixture struct{ m picker }

func newPickFixture(query string, w, h int) *pickFixture {
	cfg := modelConfig{
		now: defaultNow, home: "/home/tester", query: query,
		colors: ui.Colors{Profile: colorprofile.TrueColor, FG: lipgloss.Color("#4c4f69"), BG: lipgloss.Color("#eff1f5")},
	}
	f := &pickFixture{newPicker(context.Background(), goldenSnapshot(), cfg)}
	f.send(tea.WindowSizeMsg{Width: w, Height: h})
	return f
}

func (f *pickFixture) send(msg tea.Msg) tea.Cmd {
	next, cmd := f.m.Update(msg)
	f.m = next.(picker)
	return cmd
}

func (f *pickFixture) keys(names string) (cmd tea.Cmd) {
	for _, k := range strings.Fields(names) {
		cmd = f.send(testKey(k))
	}
	return cmd
}

func TestPickerGolden(t *testing.T) {
	for _, tc := range []struct {
		name, query, keys string
		w                 int
	}{
		{"pick", "e", "down", 100},
		{"pick-60", "e", "", 60},
		{"pick-none", "zzz", "", 80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPickFixture(tc.query, tc.w, 30)
			f.keys(tc.keys)
			checkGolden(t, tc.name, f.m.View().Content, min(tc.w, pickWidth), f.m.frame().H)
		})
	}
}

func TestPickerChooses(t *testing.T) {
	f := newPickFixture("", 100, 30)
	f.keys("c i n")
	if len(f.m.shown) != 1 {
		t.Fatalf("%d shown", len(f.m.shown))
	}
	if cmd := f.keys("enter"); cmd == nil || !f.m.chosen {
		t.Fatal("enter chooses")
	}
	if p, _ := f.m.selectedProject(); p.Title != "Cinder" {
		t.Fatalf("chose %q", p.Title)
	}
	if v := f.m.View(); v.Content != "" || v.AltScreen {
		t.Error("the picker leaves something on the screen")
	}
}

func TestPickerCancelsAndRefuses(t *testing.T) {
	for _, k := range []string{"esc", "ctrl+c"} {
		f := newPickFixture("e", 100, 30)
		if f.keys(k) == nil || f.m.chosen {
			t.Errorf("%s must cancel", k)
		}
	}
	f := newPickFixture("bolt", 100, 30)
	if f.keys("enter") != nil {
		t.Error("a project without a folder cannot be launched")
	}
	f = newPickFixture("zzz", 100, 30)
	if f.keys("enter") != nil {
		t.Error("nothing to choose")
	}
}

func TestPickerFitsASmallWindow(t *testing.T) {
	f := newPickFixture("", 60, 6)
	f.keys("down down down down down down")
	if n := strings.Count(f.m.View().Content, "\n") + 1; n >= 6 {
		t.Fatalf("%d lines in 6", n)
	}
	if f.m.projects.sel != 4 {
		t.Fatalf("selected %d", f.m.projects.sel)
	}
}
