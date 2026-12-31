package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestClicks(t *testing.T) {
	t0 := time.Unix(100, 0)
	var c Clicks
	press := func(zone string, x int, ms int) [2]bool {
		double, ok := c.Press(zone, x, 5, t0.Add(time.Duration(ms)*time.Millisecond))
		return [2]bool{double, ok}
	}
	for i, tc := range []struct {
		zone  string
		x, ms int
		want  [2]bool
	}{
		{"row:1", 4, 0, [2]bool{false, true}},
		{"row:1", 5, 200, [2]bool{true, true}},
		{"row:1", 5, 300, [2]bool{false, true}}, // a third press starts over
		{"row:1", 5, 900, [2]bool{false, true}}, // too slow
		{"row:2", 9, 1000, [2]bool{false, true}},
		{"dialog:yes", 9, 1100, [2]bool{false, false}}, // the first press opened it
		{"dialog:yes", 9, 1200, [2]bool{false, true}},
		{"", 9, 2000, [2]bool{false, true}},
		{"", 9, 2100, [2]bool{false, true}}, // nothing there is no double click
	} {
		if got := press(tc.zone, tc.x, tc.ms); got != tc.want {
			t.Errorf("press %d on %q: %v, want %v", i, tc.zone, got, tc.want)
		}
	}
}

func TestOverDetails(t *testing.T) {
	side := LayoutSpec{W: 120, H: 30, HeaderY: 2, ListShare: ListFirst}.Layout()
	below := LayoutSpec{W: 80, H: 30, HeaderY: 2, BelowRows: 6}.Layout()
	hidden := LayoutSpec{W: 80, H: 30, HeaderY: 2, NoDetails: true}.Layout()
	for _, tc := range []struct {
		l    Layout
		x, y int
		want bool
	}{
		{side, 5, 10, false}, {side, side.Detail.Min.X, 10, true}, {side, side.Detail.Min.X, 29, false},
		{below, 5, 10, false}, {below, 5, below.Detail.Min.Y, true}, {below, 5, 29, false},
		{hidden, 5, 10, false},
	} {
		if got := tc.l.OverDetails(tc.x, tc.y); got != tc.want {
			t.Errorf("%+v at %d,%d: %v", tc.l, tc.x, tc.y, got)
		}
	}
}

func TestMarks(t *testing.T) {
	for _, tc := range []struct {
		got, want []Span
	}{
		{Marks("Note and note", "NOTE"), []Span{{0, 4}, {9, 4}}},
		{Marks("bubbletea", "bub", "tea"), []Span{{0, 3}, {6, 3}}},
		{Marks("aaa", "aa"), []Span{{0, 3}}},
		{Marks("\u4f60\u597d go", "go"), []Span{{5, 2}}}, // wide letters take two cells
		{Marks("anything", ""), nil},
		{MarksLoose("fix the kit", "ftk"), []Span{{0, 1}, {4, 1}, {8, 1}}},
		{MarksLoose("fix the kit", "kit"), []Span{{8, 3}}},
		{MarksLoose("fix", "fixed"), nil},
	} {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("got %v, want %v", tc.got, tc.want)
		}
	}
}

func TestLineMarksKeepTheText(t *testing.T) {
	st := themeOf("light").Text(None)
	line := Line(20, st, Seg{X: 2, Text: "bubbletea", Style: st, Marks: []Span{{6, 3}}}, Seg{X: 8, Text: "|", Style: st})
	if got := ansi.Strip(line); got != "  bub...|"+strings.Repeat(" ", 11) || ansi.StringWidth(line) != 20 {
		t.Errorf("%q", got)
	}
	if plain := Line(20, st, Seg{X: 2, Text: "bubbletea", Style: st}); plain == Line(20, st, Seg{X: 2, Text: "bubbletea", Style: st, Marks: []Span{{0, 3}}}) {
		t.Error("the marks do not show")
	}
}

// In every window a confirmation shows its whole box, both buttons and, when
// there is one, why the last try failed.
func TestConfirmFitsEveryWindow(t *testing.T) {
	th := themeOf("light")
	c := Confirm{
		Title:  "Delete \"" + strings.Repeat("a long name ", 12) + "\"?",
		Lines:  []string{strings.Repeat("What is lost and what stays. ", 8), "It cannot be restored."},
		Action: "Delete",
		Failed: "Could not delete it: the file is in use by another program",
	}
	for w := MinWidth; w <= 130; w += 3 {
		for h := MinHeight; h <= 40; h += 4 {
			f := NewFrame(w, h)
			c.Draw(f, th)
			name := fmt.Sprintf("%dx%d", w, h)
			lines := strings.Split(ansi.Strip(f.String()), "\n")
			if len(lines) > h {
				t.Fatalf("%s: %d lines", name, len(lines))
			}
			screen := strings.Join(lines, "\n")
			for _, want := range []string{"\u250c", "\u2510", "\u2514", "\u2518", " Delete ", " Cancel ", "Could not delete it"} {
				if !strings.Contains(screen, want) {
					t.Fatalf("%s: no %q in\n%s", name, want, screen)
				}
			}
			box, _ := f.Find("dialog")
			for _, id := range []string{"dialog:yes", "dialog:no"} {
				if r, ok := f.Find(id); !ok || !r.In(box.Inset(1)) {
					t.Fatalf("%s: %s at %v is not inside %v", name, id, r, box)
				}
				if r, _ := f.Find(id); f.Hit(r.Min.X, r.Min.Y) != id {
					t.Fatalf("%s: %s is covered", name, id)
				}
			}
		}
	}
}

// Text keeps the same distance from a dialog's line on every side, and gives up
// the empty rows before anything else when the window is low.
func TestPanelPadding(t *testing.T) {
	th := themeOf("latte")
	for _, tc := range []struct{ h, padY int }{{40, 1}, {24, 1}, {18, 1}, {17, 0}, {14, 0}} {
		f := NewFrame(80, tc.h)
		in := f.Panel(th, "Title", 30, 10)
		box, _ := f.Find("dialog")
		if in.Dx() != 30 || in.Dy() != 10 {
			t.Fatalf("%d rows: content is %v", tc.h, in)
		}
		if l, r := in.Min.X-box.Min.X-1, box.Max.X-in.Max.X-1; l != 2 || r != 2 {
			t.Errorf("%d rows: %d and %d cells at the sides", tc.h, l, r)
		}
		if top, bottom := in.Min.Y-2-box.Min.Y-1, box.Max.Y-in.Max.Y-1; top != tc.padY || bottom != tc.padY {
			t.Errorf("%d rows: %d and %d empty rows, want %d", tc.h, top, bottom, tc.padY)
		}
	}
}

func TestLongMenuShowsTheSelection(t *testing.T) {
	th := themeOf("latte")
	items := make([]MenuItem, 40)
	for i := range items {
		items[i] = MenuItem{ID: fmt.Sprint(i), Label: fmt.Sprintf("file-%02d", i)}
	}
	m := NewMenu(items, 0, 3, 80, 20)
	for i := range items {
		f := NewFrame(80, 20)
		m.Draw(f, th)
		if r, ok := f.Find(fmt.Sprintf("menu:%d", i)); !ok || f.Hit(r.Min.X, r.Min.Y) != fmt.Sprintf("menu:%d", i) {
			t.Fatalf("row %d is selected but not on screen", i)
		}
		m.Move(1)
	}
}
