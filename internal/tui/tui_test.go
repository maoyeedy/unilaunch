package tui

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

// --- frames --------------------------------------------------------------------

func TestGolden(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
		keys string
	}{
		{"projects-wide", 120, 30, ""},
		{"projects-80", 80, 24, ""},
		{"projects-60", 60, 24, ""},
		{"projects-40", 40, 20, ""},
		{"too-small", 39, 19, ""},
		{"details-hidden", 120, 30, "i"},
		{"editors-wide", 120, 30, "2"},
		{"editors-60", 60, 24, "2"},
		{"search", 120, 30, "/ c i n"},
		{"search-empty", 120, 30, "/ z z"},
		{"not-installed-60", 60, 24, "end"},
		{"menu", 120, 30, "m"},
		{"menu-missing", 120, 30, "down down m"},
		{"remove", 120, 30, "d"},
		{"help", 120, 30, "?"},
		{"help-40", 40, 20, "?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, goldenSnapshot())
			f.resize(tc.w, tc.h)
			f.keys(tc.keys)
			checkGolden(t, tc.name, f.view(), tc.w, tc.h)
		})
	}
}

func TestResizeKeepsEveryFrameInBounds(t *testing.T) {
	f := newFixture(t, benchSnapshot(60))
	for _, keys := range []string{"", "2", "1 m", "esc a", "esc d", "esc ?", "esc / p"} {
		f.keys(keys)
		for _, size := range [][2]int{{100, 30}, {60, 20}, {39, 19}, {80, 24}, {40, 20}, {200, 60}} {
			f.resize(size[0], size[1])
			assertFrameSize(t, f.view(), size[0], size[1])
		}
	}
}

func TestButtonsStayPut(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	want := f.zone("cmd:" + cmdLaunch)
	for range f.m.shown {
		if r, ok := f.m.frame().Find("cmd:" + cmdLaunch); ok && r.Min != want.Min {
			t.Fatalf("Launch moved from %v to %v on %s", want, r, f.m.selectedPath())
		}
		f.keys("down")
	}
}

func TestFirstFrameWaitsForTheTerminalColours(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	m := newModel(f.ctx, f.cancel, f.client, goldenSnapshot(), modelConfig{tick: f.ticker.tick, now: f.clock.Now, home: "/home/tester"})
	m.w, m.h = 120, 30
	if m.View().Content != "" {
		t.Fatal("painted before the colours were known")
	}
	next, _ := m.Update(ui.ColorsTimeoutMsg{})
	if next.(Model).View().Content == "" {
		t.Fatal("still blank after the wait")
	}
}

// --- styles --------------------------------------------------------------------

func cells(content string, w, h int) *lipgloss.Canvas {
	return lipgloss.NewCanvas(w, h).Compose(lipgloss.NewLayer(content))
}

func TestOneFilledButton(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	accent := f.m.theme.Accent
	filled := func() (rows int) {
		c := cells(f.view(), 120, 30)
		for y := range 30 {
			for x := range 120 {
				if sameColor(c.CellAt(x, y).Style, accent) {
					rows++
					break
				}
			}
		}
		return rows
	}
	if n := filled(); n != 2 {
		t.Errorf("list: %d accent rows, want the selected row and Launch", n)
	}
	for _, key := range []string{"m", "d", "a"} {
		f.keys(key)
		if n := filled(); n > 1 {
			t.Errorf("%s: %d accent rows, want at most the default action", key, n)
		}
		f.keys("esc")
	}
}

func sameColor(s uv.Style, want interface{ RGBA() (r, g, b, a uint32) }) bool {
	if s.Bg == nil {
		return false
	}
	r, g, b, _ := s.Bg.RGBA()
	wr, wg, wb, _ := want.RGBA()
	return r == wr && g == wg && b == wb
}

func TestSelectionSpansTheRow(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	r := f.zone("project:0")
	c := cells(f.view(), 120, 30)
	for x := r.Min.X; x < r.Max.X; x++ {
		if !sameColor(c.CellAt(x, r.Min.Y).Style, f.m.theme.Accent) {
			t.Fatalf("gap in the selection at column %d", x)
		}
	}
}

func TestNoFaintAndNoRoundedCorners(t *testing.T) {
	for _, noColor := range []bool{false, true} {
		f := newFixture(t, goldenSnapshot(), func(c *modelConfig) { c.colors.NoColor = noColor })
		f.resize(120, 30)
		for _, keys := range []string{"", "m", "esc d", "esc a", "esc ?", "esc 2"} {
			f.keys(keys)
			v := f.view()
			if strings.Contains(v, "\x1b[2m") || strings.Contains(v, "\x1b[2;") {
				t.Errorf("%q uses faint", keys)
			}
			if strings.ContainsAny(v, "\u256d\u256e\u2570\u256f") {
				t.Errorf("%q has rounded corners", keys)
			}
		}
	}
}

func TestNoColor(t *testing.T) {
	f := newFixture(t, goldenSnapshot(), func(c *modelConfig) { c.colors.NoColor = true })
	f.resize(120, 30)
	c := cells(f.view(), 120, 30)
	for y := range 30 {
		for x := range 120 {
			if s := c.CellAt(x, y).Style; s.Fg != nil || s.Bg != nil {
				t.Fatalf("colour at %d,%d", x, y)
			}
		}
	}
	row := f.zone("project:0")
	if c.CellAt(row.Min.X, row.Min.Y).Style.Attrs&uv.AttrReverse == 0 {
		t.Error("the selection needs reverse video")
	}
	checkGolden(t, "no-color", f.view(), 120, 30)
	f.keys("m")
	checkGolden(t, "no-color-menu", f.view(), 120, 30)
}

// --- keys and mouse ------------------------------------------------------------

// Every command that has a key must be reachable by it, and every action the
// screen shows must name the key that runs it.
func TestCommandsHaveDistinctKeys(t *testing.T) {
	seen := map[string]string{}
	for _, c := range commands {
		for _, k := range c.keys.Keys() {
			if other := seen[k]; other != "" {
				t.Errorf("%q runs both %s and %s", k, other, c.id)
			}
			seen[k] = c.id
		}
	}
	for _, it := range newFixture(t, goldenSnapshot()).m.menuItems(core.Project{Running: true}) {
		if it.ID != "" && it.ID != cmdClose && it.Key == "" {
			t.Errorf("menu item %q shows no key", it.Label)
		}
	}
}

func TestNavigation(t *testing.T) {
	f := newFixture(t, benchSnapshot(50))
	f.resize(120, 30)
	rows := f.m.layout().Rows
	for _, tc := range []struct {
		keys string
		want int
	}{
		{"up", 0}, {"down j", 2}, {"k", 1}, {"end", 49}, {"down", 49}, {"home", 0}, {"pgdown", rows}, {"pgup", 0},
	} {
		f.keys(tc.keys)
		if f.m.projects.sel != tc.want {
			t.Fatalf("%s: selection %d, want %d", tc.keys, f.m.projects.sel, tc.want)
		}
		f.zone("project:" + strconv.Itoa(tc.want)) // on screen
	}
	f.send(tea.MouseWheelMsg{X: 5, Y: 10, Button: tea.MouseWheelDown})
	if f.m.projects.off != 3 || f.m.projects.sel != 3 {
		t.Fatalf("wheel: %+v", f.m.projects)
	}
}

func TestSearch(t *testing.T) {
	snap := goldenSnapshot()
	// Matches "echo" by its path only.
	snap.Projects[0].Path = "/home/tester/echo/Aurora"
	f := newFixture(t, snap)
	f.resize(120, 30)
	f.keys("/ e c h o")
	if len(f.m.shown) != 2 || f.m.shown[0].Title != "Echo" {
		t.Fatalf("a name match comes first, got %v", titles(f.m.shown))
	}
	if f.m.View().Cursor == nil {
		t.Error("the search field needs the terminal's cursor")
	}
	f.keys("down")
	if f.m.selectedPath() != snap.Projects[0].Path {
		t.Fatal("down must move the selection while typing")
	}
	f.keys("esc")
	if len(f.m.shown) != 5 || f.m.focus != focusList || f.m.selectedPath() != snap.Projects[0].Path {
		t.Fatal("esc must clear the search and keep the selection")
	}
	f.keys("/ q")
	if f.m.search.Value() != "q" {
		t.Fatal("letters are text while typing")
	}
	f.send(tea.PasteMsg{Content: "\x1b[31mx\x1b[0m\ny"})
	if f.m.search.Value() != "qx" {
		t.Fatalf("paste: %q", f.m.search.Value())
	}
}

func TestSearchThenEnterLaunches(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.keys("/ c i n")
	f.process(f.key("enter"))
	if !f.called("open", "/home/tester/work/Cinder") {
		t.Fatalf("calls %v", f.runner.Calls())
	}
}

func TestClicks(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.click("project:1")
	if f.m.projects.sel != 1 || f.called("open", "/home/tester/work/Cinder") {
		t.Fatal("one click selects")
	}
	f.click("sort:" + strconv.Itoa(int(core.SortTitle)))
	if f.m.sortCol != core.SortTitle || f.m.sortDesc {
		t.Fatal("a column title sorts")
	}
	f.click("sort:" + strconv.Itoa(sortID(core.SortRecent)))
	if f.m.sortCol != core.SortRecent || !f.m.sortDesc {
		t.Fatal("the Modified column sorts")
	}
	f.click("cmd:" + cmdSearch)
	if f.m.focus != focusSearch {
		t.Fatal("the search field takes focus")
	}
	f.click("cmd:" + cmdEditors)
	if f.m.tab != tabEditors {
		t.Fatal("a tab opens")
	}
	f.click("cmd:" + cmdProjects)
	f.click("cmd:" + cmdAdd)
	if _, ok := f.m.dialog.(*addDialog); !ok {
		t.Fatal("Add project opens its dialog")
	}
	f.click("dialog:cancel")
	f.click("cmd:" + cmdHelp)
	if f.m.dialog == nil {
		t.Fatal("footer hints are clickable")
	}
	f.click("dialog")
	if f.m.dialog != nil {
		t.Fatal("a click closes the help")
	}
	f.keys("d")
	f.zone("dialog:yes")
	f.zone("dialog:no")
	f.click("dialog:no")
	if f.m.dialog != nil {
		t.Fatal("Cancel closes the remove dialog")
	}
}

func TestDoubleClickLaunches(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.process(f.click("project:1"))
	f.clock.Advance(time.Second)
	f.process(f.click("project:1"))
	if f.called("open", "/home/tester/work/Cinder") {
		t.Fatal("two slow clicks are not a double click")
	}
	f.process(f.click("project:1"))
	if !f.called("open", "/home/tester/work/Cinder") {
		t.Fatal("a double click launches")
	}
}

func TestMenu(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	r := f.zone("project:1")
	f.send(tea.MouseClickMsg{X: 20, Y: r.Min.Y, Button: tea.MouseRight})
	if f.m.menu == nil || f.m.projects.sel != 1 {
		t.Fatal("a right click selects the row and opens its menu")
	}
	d := f.zone("menu:" + cmdRemove)
	f.send(tea.MouseMotionMsg{X: d.Min.X + 1, Y: d.Min.Y})
	if f.m.menu.Selected() != cmdRemove {
		t.Fatal("hover selects")
	}
	f.click("menu:" + cmdRemove)
	if _, ok := f.m.dialog.(*removeDialog); !ok || f.m.menu != nil {
		t.Fatal("an item runs its command")
	}
	f.keys("esc m d")
	if _, ok := f.m.dialog.(*removeDialog); !ok {
		t.Fatal("a shown key works in the menu")
	}
	f.keys("esc m")
	f.send(tea.MouseClickMsg{X: 100, Y: 25, Button: tea.MouseLeft})
	if f.m.menu != nil {
		t.Fatal("a click elsewhere closes the menu")
	}
}

func TestQuit(t *testing.T) {
	for _, keys := range []string{"q", "ctrl+c", "ctrl+q", "/ ctrl+c", "a ctrl+q", "m ctrl+c"} {
		f := newFixture(t, goldenSnapshot())
		f.resize(120, 30)
		parts := strings.Fields(keys)
		f.keys(strings.Join(parts[:len(parts)-1], " "))
		if !quits(f.key(parts[len(parts)-1])) {
			t.Errorf("%s does not quit", keys)
		}
	}
}

func quits(cmd tea.Cmd) bool {
	for _, msg := range drainCmd(cmd) {
		if _, ok := msg.(tea.QuitMsg); ok {
			return true
		}
	}
	return false
}

func TestEditors(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.keys("/ b o l t tab tab enter")
	if f.m.tab != tabEditors || f.m.focus != focusEditorProjects {
		t.Fatalf("tab %v focus %v", f.m.tab, f.m.focus)
	}
	f.keys("down enter")
	if f.m.tab != tabProjects || f.m.search.Value() != "" {
		t.Fatal("going to a project the search hides must clear the search")
	}
	if p, _ := f.m.selectedProject(); p.Title != "Aurora" {
		t.Fatalf("selected %q", p.Title)
	}
	f.keys("2 enter esc")
	if f.m.focus != focusList {
		t.Fatal("esc goes back to the editors")
	}
	f.keys("enter")
	f.resize(60, 24)
	if f.m.focus != focusList {
		t.Fatal("focus must leave a list that is gone")
	}
}

// --- actions --------------------------------------------------------------------

func TestActionsCallTheCLI(t *testing.T) {
	const path = "/home/tester/UnityProjects/Aurora"
	for _, tc := range []struct {
		name, keys string
		want       []string
		notice     string
	}{
		{"unpin", "f", []string{"unpin", path}, ""},
		{"remove", "d y", []string{"remove", path}, "Removed Aurora from Hub"},
		{"remove with the button", "d tab enter", []string{"remove", path}, "Removed Aurora from Hub"},
		{"close", "m down down enter", []string{"close", path}, "Closed Aurora"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, goldenSnapshot())
			f.serve(goldenSnapshot())
			f.resize(120, 30)
			parts := strings.Fields(tc.keys)
			f.keys(strings.Join(parts[:len(parts)-1], " "))
			f.process(f.key(parts[len(parts)-1]))
			if !f.called(tc.want...) {
				t.Fatalf("calls: %v", f.runner.Calls())
			}
			if got := f.noticeText(); got != tc.notice {
				t.Errorf("notice %q, want %q", got, tc.notice)
			}
			if f.m.working != "" || f.m.selectedPath() != path {
				t.Errorf("working %q, selected %q", f.m.working, f.m.selectedPath())
			}
		})
	}
}

func TestRemoveDefaultsToCancel(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.keys("d")
	f.process(f.key("enter"))
	if f.m.dialog != nil || len(f.runner.Calls()) != 0 {
		t.Fatalf("enter must cancel, calls %v", f.runner.Calls())
	}
}

func TestFailureIsShown(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.runner.SetHandler(func([]string) ([]byte, []byte, int, error) { return cliFailure("no license"), nil, 1, nil })
	f.keys("down")
	f.process(f.key("enter"))
	requireContains(t, stripFrame(f.view()), "Could not launch Cinder: no license", "footer")
	if f.m.working != "" || len(f.m.starting) > 0 {
		t.Fatal("a failed launch must leave the launcher usable")
	}
	f.send(noticeExpireMsg{f.m.noticeSeq - 1})
	if f.m.notice == nil {
		t.Fatal("an old timer must not hide a newer notice")
	}
	f.send(noticeExpireMsg{f.m.noticeSeq})
	if f.m.notice != nil {
		t.Fatal("the notice stays")
	}
}

func TestMissingProjectDoesNotLaunch(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.keys("/ b o l t")
	f.process(f.key("enter"))
	if len(f.runner.Calls()) != 0 {
		t.Fatalf("calls %v", f.runner.Calls())
	}
	requireContains(t, stripFrame(f.view()), "not connected", "dialog")
	if r, ok := f.m.frame().Find("cmd:" + cmdLaunch); ok && r.Min.Y < 29 {
		t.Error("a disabled button must not answer to clicks")
	}
}

func TestOneActionAtATime(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.keys("down")
	if f.key("f") == nil {
		t.Fatal("no command")
	}
	for _, k := range []string{"enter", "f", "r", "d"} {
		if f.key(k) != nil || f.m.dialog != nil {
			t.Errorf("%s ran during another action", k)
		}
	}
}

func TestRefreshKeepsTheLastGoodRows(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.keys("down down")
	path := f.m.selectedPath()
	f.runner.SetHandler(func([]string) ([]byte, []byte, int, error) { return nil, nil, 0, errors.New("boom") })
	f.process(f.key("r"))
	if len(f.m.shown) != 5 || f.m.selectedPath() != path || len(f.m.snap.Editors) != 2 {
		t.Fatal("rows were lost")
	}
	requireContains(t, f.noticeText(), "Could not refresh", "notice")
}

func TestLoadErrorIsExplained(t *testing.T) {
	f := newFixture(t, core.Snapshot{ProjectsErr: errors.New("boom"), EditorsErr: errors.New("boom")})
	f.resize(120, 30)
	v := stripFrame(f.view())
	requireContains(t, v, "Could not load projects", "list")
	requireContains(t, v, "Press r to try again", "list")
	requireNotContains(t, v, "not installed", "unknown editors are not missing editors")
}

func TestOpenFolderAndSolution(t *testing.T) {
	dir := t.TempDir()
	snap := core.Snapshot{Projects: []core.Project{{Title: "P", Path: dir}}}
	var opened []string
	f := newFixture(t, snap, func(c *modelConfig) {
		c.open = func(p string, _ bool) error { opened = append(opened, p); return nil }
	})
	f.resize(120, 30)
	f.process(f.key("s"))
	requireContains(t, f.noticeText(), "no .slnx or .sln", "notice")
	sln := filepath.Join(dir, "P.sln")
	if err := os.WriteFile(sln, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.process(f.key("s"))
	f.process(f.key("e"))
	if len(opened) != 2 || opened[0] != sln || opened[1] != dir {
		t.Fatalf("opened %v", opened)
	}
}

// --- add ------------------------------------------------------------------------

func unityDir(t *testing.T, parent, name string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(filepath.Join(dir, "ProjectSettings"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ProjectSettings", "ProjectVersion.txt"), []byte("m_EditorVersion: 6000.0.32f1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAddByBrowsing(t *testing.T) {
	home := t.TempDir()
	game := unityDir(t, filepath.Join(home, "work"), "game")
	f := newFixture(t, goldenSnapshot(), func(c *modelConfig) { c.home = home })
	f.resize(120, 30)
	f.process(f.key("a"))
	d := f.m.dialog.(*addDialog)
	if d.focus != addList || d.path() != filepath.Join(home, "work") {
		t.Fatalf("the first folder starts selected, got %q", d.path())
	}
	requireContains(t, stripFrame(f.view()), "Not a Unity project", "dialog")
	if f.process(f.key("enter")); f.m.dialog == nil {
		t.Fatal("enter on a plain folder must not add it")
	}
	f.process(f.key("left"))
	if d.path() != filepath.Join(home, "work") {
		t.Fatalf("going up selects the folder it came from, got %q", d.path())
	}
	f.process(f.key("enter"))
	requireContains(t, stripFrame(f.view()), "Unity project, editor version 6000.0.32f1", "dialog")
	f.process(f.key("enter"))
	if !f.called("add", game) {
		t.Fatalf("calls %v", f.runner.Calls())
	}
}

func TestAddByPasting(t *testing.T) {
	game := unityDir(t, t.TempDir(), "game")
	f := newFixture(t, goldenSnapshot(), func(c *modelConfig) { c.home = t.TempDir() })
	f.resize(80, 24)
	f.process(f.key("a"))
	d := f.m.dialog.(*addDialog)
	f.process(d.setPath(""))
	requireContains(t, stripFrame(f.view()), "Type or paste a folder path", "placeholder")
	f.process(f.send(tea.PasteMsg{Content: "\"" + game + "\"\n"}))
	f.process(f.click("dialog:add"))
	if !f.called("add", game) {
		t.Fatalf("calls %v", f.runner.Calls())
	}
}

func titles(ps []core.Project) (out []string) {
	for _, p := range ps {
		out = append(out, p.Title)
	}
	return out
}

func TestEditorFolder(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Program Files\Unity\Hub\Editor\6000.3.27f1\Editor\Unity.exe`: `C:\Program Files\Unity\Hub\Editor\6000.3.27f1`,
		"/opt/Unity/Hub/Editor/6000.3.27f1/Editor/Unity":                 "/opt/Unity/Hub/Editor/6000.3.27f1",
		"/Applications/Unity/Hub/Editor/6000.3.27f1":                     "/Applications/Unity/Hub/Editor/6000.3.27f1",
	} {
		if got := editorFolder(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

// --- slow or changing data --------------------------------------------------------

func TestMenuFollowsItsProjectThroughAReload(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.keys("m")
	f.m.menu.Select(cmdFolder)
	path := f.m.selectedPath()

	next := goldenSnapshot()
	f.send(workspaceMsg{snap: next, seq: f.m.loadSeq})
	if f.m.menu == nil || f.m.menu.Selected() != cmdFolder || f.m.selectedPath() != path {
		t.Fatal("a reload must not disturb a menu whose project is still there")
	}
	next = goldenSnapshot()
	for i, p := range next.Projects {
		if p.Path == path {
			next.Projects = append(next.Projects[:i:i], next.Projects[i+1:]...)
			break
		}
	}
	f.send(workspaceMsg{snap: next, seq: f.m.loadSeq})
	if f.m.menu != nil {
		t.Fatal("the menu of a project that is gone must close, not act on another one")
	}
}

func TestDoneButNotRefreshed(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.runner.SetHandler(func(args []string) ([]byte, []byte, int, error) {
		if argsContain(args, "projects", "--all") {
			return cliFailure("offline"), nil, 1, nil
		}
		return defaultFakeResult(args), nil, 0, nil
	})
	f.keys("d")
	f.process(f.key("y"))
	requireContains(t, f.noticeText(), "Removed Aurora from Hub", "notice")
	requireContains(t, f.noticeText(), "offline", "notice")
	if !f.m.notice.failed {
		t.Error("stale rows are a failure")
	}
}

func TestCLITextCannotControlTheTerminal(t *testing.T) {
	const evil = "\x1b[31mX\x1b]0;Y\x07"
	snap := goldenSnapshot()
	for i := range snap.Projects {
		p := &snap.Projects[i]
		p.Title, p.Version, p.RenderPipeline, p.BuildTarget = evil, evil, evil, evil
		p.IsFavorite = true
	}
	for i := range snap.Editors {
		e := &snap.Editors[i]
		e.Version, e.Modules, e.Architecture = evil, evil, evil
	}
	f := newFixture(t, snap)
	for _, w := range []int{60, 120} {
		f.resize(w, 30)
		for _, k := range []string{"1", "m", "esc", "d", "esc", "2"} {
			f.key(k)
			if v := f.view(); strings.Contains(v, "\x1b[31mX") || strings.Contains(v, "\x1b]0;") {
				t.Errorf("width %d after %s: an escape sequence got through", w, k)
			}
		}
	}
	f.send(doneMsg{err: errors.New(evil), failure: "Failed"})
	if v := f.view(); strings.Contains(v, "\x1b[31mX") || strings.Contains(v, "\x1b]0;") {
		t.Error("an escape sequence got through in an error")
	}
	f = newFixture(t, core.Snapshot{ProjectsErr: errors.New(evil)})
	f.resize(120, 30)
	if v := f.view(); strings.Contains(v, "\x1b[31mX") || strings.Contains(v, "\x1b]0;") {
		t.Error("an escape sequence got through in a load error")
	}
}

func TestEditorDoubleClickOpensItsProjects(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.keys("2")
	f.click("editor:0")
	if f.m.focus != focusList {
		t.Fatal("one click only selects")
	}
	f.click("editor:0")
	if f.m.focus != focusEditorProjects {
		t.Fatal("a double click goes to the editor's projects")
	}
}

func TestAddKeepsItsSelectionVisible(t *testing.T) {
	home := t.TempDir()
	for i := range 30 {
		if err := os.Mkdir(filepath.Join(home, "dir"+string(rune('A'+i))), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f := newFixture(t, goldenSnapshot(), func(c *modelConfig) { c.home = home })
	f.resize(120, 40)
	f.process(f.key("a"))
	f.process(f.key("down"))
	for range 16 {
		f.process(f.key("down"))
	}
	f.resize(120, 20)
	f.zone("dialog:" + strconv.Itoa(f.m.dialog.(*addDialog).list.sel))
}

func TestAddWaitsForASlowFolder(t *testing.T) {
	game := unityDir(t, t.TempDir(), "game")
	f := newFixture(t, goldenSnapshot(), func(c *modelConfig) { c.home = t.TempDir() })
	f.resize(80, 24)
	listing := f.key("a")
	answer := f.send(tea.PasteMsg{Content: game})
	if f.key("enter"); f.m.dialog == nil || f.m.working != "" {
		t.Fatal("nothing can be added before the folder is known")
	}
	f.process(listing) // late, and no longer what the field says
	d := f.m.dialog.(*addDialog)
	if d.path() != game || len(d.rows) == 0 {
		t.Fatalf("a late listing replaced the typed path: %q, %d rows", d.path(), len(d.rows))
	}
	f.process(answer)
	if !f.called("add", game) {
		t.Fatal("enter was lost")
	}

	f.process(f.key("a"))
	answer = f.send(tea.PasteMsg{Content: game})
	f.keys("enter esc")
	f.process(answer)
	if f.m.dialog != nil || f.m.working != "" {
		t.Fatal("esc must drop a waiting enter")
	}
}

// Windows Terminal draws bold as a brighter colour, not a heavier font, unless
// the text has an RGB colour.
func TestBoldTextHasItsOwnColour(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	for _, k := range []string{"1", "a", "esc", "?", "esc", "2"} {
		f.process(f.key(k))
		canvas := cells(f.view(), 120, 30)
		for y := range 30 {
			for x := range 120 {
				c := canvas.CellAt(x, y)
				if c == nil || c.Content == " " || c.Style.Attrs&uv.AttrBold == 0 {
					continue
				}
				if _, ok := c.Style.Fg.(color.RGBA); !ok {
					t.Fatalf("after %s: bold %q at %d,%d has foreground %v", k, c.Content, x, y, c.Style.Fg)
				}
			}
		}
	}
}

func TestEnterSwitchesToARunningProject(t *testing.T) {
	snap := goldenSnapshot()
	pid := 4242
	snap.Running = []core.RunningEditor{{ProjectPath: "/home/tester/work/Cinder", Version: "6000.0.32f1", PID: &pid}}
	var focused []int
	var failure error
	f := newFixture(t, snap, func(c *modelConfig) {
		c.focus = func(pid int) error { focused = append(focused, pid); return failure }
	})
	f.resize(120, 30)
	v := stripFrame(f.view())
	requireContains(t, v, "enter switch to editor", "footer")
	requireContains(t, v, " Switch to ", "button")
	requireNotContains(t, v, "Launch", "screen")

	failure = errors.New("its window was not found")
	f.process(f.key("enter"))
	requireContains(t, f.noticeText(), "Could not switch to Cinder", "notice")
	failure = nil
	f.process(f.key("enter"))
	if len(focused) != 2 || focused[1] != pid {
		t.Fatalf("focused %v", focused)
	}
	if n := len(f.runner.Calls()); n != 0 {
		t.Errorf("%d unity calls", n)
	}
}

func TestEnterInstallsAMissingEditor(t *testing.T) {
	snap := goldenSnapshot()
	snap.Projects[3].Changeset = "abc123"
	var opened []string
	f := newFixture(t, snap, func(c *modelConfig) {
		c.open = func(p string, _ bool) error { opened = append(opened, p); return nil }
	})
	f.resize(100, 30)
	f.keys("/ d r i f t")
	requireContains(t, stripFrame(f.view()), "enter install editor", "footer")
	f.process(f.key("enter"))
	if len(opened) != 1 || opened[0] != "unityhub://6000.1.0f1/abc123" || len(f.runner.Calls()) != 0 {
		t.Fatalf("opened %v", opened)
	}
	requireContains(t, f.noticeText(), "Unity Hub", "notice")

	f.m.snap.Projects[3].Changeset = ""
	f.m.rebuild("")
	f.process(f.key("enter"))
	requireContains(t, f.noticeText(), "Install Unity 6000.1.0f1 in Unity Hub", "notice")
	if len(opened) != 1 {
		t.Error("opened a link without a changeset")
	}
}

func TestComingBackReloadsQuietly(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	if f.send(tea.FocusMsg{}) != nil {
		t.Fatal("loaded again right after the start")
	}
	list := goldenSnapshot().Projects[:2]
	f.runner.SetHandler(func(args []string) ([]byte, []byte, int, error) {
		if argsContain(args, "projects", "--all") {
			return projectsEnvelope(list), nil, 0, nil
		}
		return defaultFakeResult(args), nil, 0, nil
	})
	f.clock.Advance(time.Minute)
	cmd := f.send(tea.FocusMsg{})
	if cmd == nil || f.m.working != "" {
		t.Fatal("must load without a sign of it")
	}
	f.process(cmd)
	if len(f.m.shown) != 2 || f.m.notice != nil {
		t.Fatalf("%d projects, notice %v", len(f.m.shown), f.m.notice)
	}

	// An action started meanwhile makes the answer out of date.
	f.clock.Advance(time.Minute)
	stale := f.send(tea.FocusMsg{})()
	list = nil
	f.key("f")
	f.send(stale)
	if f.m.working == "" {
		t.Error("the quiet load ended someone else's action")
	}

	// A failure nobody asked about is not reported.
	g := newFixture(t, goldenSnapshot())
	g.resize(120, 30)
	g.runner.SetHandler(func([]string) ([]byte, []byte, int, error) { return nil, nil, 0, errors.New("boom") })
	g.clock.Advance(time.Minute)
	g.process(g.send(tea.FocusMsg{}))
	if g.m.notice != nil || len(g.m.shown) != 5 {
		t.Error("a quiet failure changed the screen")
	}
}

func TestLaunchStaysOpenAndShowsTheStart(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	f.keys("down")
	running := []byte(`{"success":true,"data":{"items":[]}}`)
	launches := 0
	f.runner.SetHandler(func(args []string) ([]byte, []byte, int, error) {
		switch {
		case argsContain(args, "projects", "--all"):
			return projectsEnvelope(goldenSnapshot().Projects), nil, 0, nil
		case argsContain(args, "editors", "running"):
			return running, nil, 0, nil
		case argsContain(args, "editors", "-i"):
			return editorsEnvelope(goldenSnapshot().Editors), nil, 0, nil
		case argsContain(args, "open"):
			launches++
		}
		return defaultFakeResult(args), nil, 0, nil
	})
	for _, msg := range f.process(f.key("enter")) {
		if _, quit := msg.(tea.QuitMsg); quit {
			t.Fatal("a launch must not close the list")
		}
	}
	requireContains(t, f.noticeText(), "Launched Cinder", "notice")
	requireContains(t, stripFrame(f.view()), "Starting", "row")
	f.process(f.key("enter"))
	requireContains(t, f.noticeText(), "Cinder is already starting", "notice")
	if launches != 1 {
		t.Fatalf("%d launches", launches)
	}

	running = []byte(`{"success":true,"data":{"items":[{"projectPath":"/home/tester/work/Cinder","version":"6000.0.32f1","pid":7}]}}`)
	f.clock.Advance(3 * time.Second)
	f.process(f.send(watchMsg{}))
	if p, _ := f.m.selectedProject(); !p.Running || f.m.isStarting(p) {
		t.Fatalf("%+v", p)
	}
	f.clock.Advance(watchFor)
	if f.send(watchMsg{}) != nil {
		t.Error("still looking after the editor came up")
	}

	// An editor that never comes up stays Starting through the quick look
	// window and can be launched again after the limit.
	echo := core.Project{Path: "/home/tester/UnityProjects/Echo"}
	f.m.starting[core.NormalizePathKey(echo.Path)] = f.clock.Now()
	f.clock.Advance(startingFor)
	if !f.m.isStarting(echo) {
		t.Error("Starting ended after the first minute of a long import")
	}
	f.clock.Advance(startingLimit - startingFor)
	if f.m.isStarting(echo) || f.send(watchMsg{}) != nil {
		t.Error("starting for ever")
	}
}

// Unity's window closes some seconds before its process ends, so the look on
// coming back still finds it running.
func TestClosedEditorIsNoticedWithoutAnotherVisit(t *testing.T) {
	f := newFixture(t, goldenSnapshot())
	f.resize(120, 30)
	const up = `{"success":true,"data":{"items":[{"projectPath":"/home/tester/work/Cinder","version":"6000.0.32f1","pid":7}]}}`
	running, loads := []byte(up), 0
	f.runner.SetHandler(func(args []string) ([]byte, []byte, int, error) {
		switch {
		case argsContain(args, "projects", "--all"):
			loads++
			return projectsEnvelope(goldenSnapshot().Projects), nil, 0, nil
		case argsContain(args, "editors", "running"):
			return running, nil, 0, nil
		case argsContain(args, "editors", "-i"):
			return editorsEnvelope(goldenSnapshot().Editors), nil, 0, nil
		}
		return defaultFakeResult(args), nil, 0, nil
	})
	isRunning := func() bool {
		for _, p := range f.m.snap.Projects {
			if p.Running {
				return true
			}
		}
		return false
	}
	f.clock.Advance(time.Minute)
	f.process(f.send(tea.FocusMsg{}))
	if !isRunning() || !f.m.watching {
		t.Fatal("must keep looking while an editor runs")
	}
	f.clock.Advance(3 * time.Second)
	f.process(f.send(watchMsg{}))
	if !isRunning() || loads != 1 {
		t.Fatalf("%d full loads while nothing changed", loads)
	}
	running = []byte(`{"success":true,"data":{"items":[]}}`)
	f.clock.Advance(3 * time.Second)
	f.process(f.send(watchMsg{}))
	if isRunning() || loads != 2 || f.m.notice != nil {
		t.Fatalf("running %v after %d loads, notice %v", isRunning(), loads, f.m.notice)
	}

	// An editor that stays open is not looked at for ever.
	running = []byte(up)
	f.clock.Advance(time.Minute)
	f.process(f.send(tea.FocusMsg{}))
	f.clock.Advance(watchFor)
	if f.send(watchMsg{}) != nil || f.m.watching {
		t.Error("looking for ever")
	}
}

// --- starting --------------------------------------------------------------------

func runningEnvelope(paths ...string) []byte {
	items := make([]any, len(paths))
	for i, p := range paths {
		items[i] = map[string]any{"projectPath": p, "version": "6000.0.32f1", "pid": 7}
	}
	return mustJSON(map[string]any{"success": true, "command": "editors", "data": map[string]any{"items": items}})
}

func serveStarting(f *fixture, snap core.Snapshot, running func() []byte) {
	f.runner.SetHandler(func(args []string) ([]byte, []byte, int, error) {
		switch {
		case argsContain(args, "projects", "--all"):
			return projectsEnvelope(snap.Projects), nil, 0, nil
		case argsContain(args, "editors", "-i"):
			return editorsEnvelope(snap.Editors), nil, 0, nil
		case argsContain(args, "editors", "running"):
			return running(), nil, 0, nil
		}
		return defaultFakeResult(args), nil, 0, nil
	})
}

func openCalls(f *fixture) (n int) {
	for _, c := range f.runner.Calls() {
		if argsContain(c.args, "open") {
			n++
		}
	}
	return n
}

func TestStartingLastsWhileTheFirstImportIsLong(t *testing.T) {
	snap := goldenSnapshot()
	snap.Running = nil
	running := runningEnvelope()
	f := newFixture(t, snap)
	serveStarting(f, snap, func() []byte { return running })
	f.resize(120, 30)
	f.keys("down") // Cinder
	f.process(f.key("enter"))
	p, _ := f.m.selectedProject()
	if !f.m.isStarting(p) {
		t.Fatal("the launched project is not Starting")
	}

	// Past the old one-minute mark Unity is still importing.
	f.clock.Advance(2 * time.Minute)
	p, _ = f.m.selectedProject()
	if !f.m.isStarting(p) {
		t.Fatal("Starting ended after a minute while Unity was still importing")
	}
	before := openCalls(f)
	f.process(f.key("enter"))
	if got := f.noticeText(); got != "Cinder is already starting" {
		t.Fatalf("enter on a Starting project: notice %q", got)
	}
	if after := openCalls(f); after != before {
		t.Fatalf("%d launches while Starting", after-before)
	}

	// Once the editor appears the row becomes Running.
	running = runningEnvelope("/home/tester/work/Cinder")
	f.process(f.send(watchMsg{}))
	p, _ = f.m.selectedProject()
	if !p.Running || f.m.isStarting(p) {
		t.Fatalf("after the editor came up: Running=%v Starting=%v", p.Running, f.m.isStarting(p))
	}
}

func TestStartingLooksOftenThenRarely(t *testing.T) {
	snap := goldenSnapshot()
	snap.Running = nil
	running := runningEnvelope()
	f := newFixture(t, snap)
	serveStarting(f, snap, func() []byte { return running })
	f.resize(120, 30)
	f.keys("down")
	f.process(f.key("enter"))

	lastLook := func() time.Duration {
		f.ticker.mu.Lock()
		defer f.ticker.mu.Unlock()
		for i := len(f.ticker.reqs) - 1; i >= 0; i-- {
			if _, ok := f.ticker.reqs[i].fn(time.Time{}).(watchMsg); ok {
				return f.ticker.reqs[i].d
			}
		}
		t.Fatal("no watch tick")
		return 0
	}
	if d := lastLook(); d != startingQuickEvery {
		t.Fatalf("first look in %v, want %v", d, startingQuickEvery)
	}

	f.clock.Advance(30 * time.Second)
	look := f.send(watchMsg{})
	if look == nil {
		t.Fatal("no look while Starting")
	}
	if second := f.send(watchMsg{}); second != nil {
		t.Fatal("two looks ran at once")
	}
	f.process(look)
	if d := lastLook(); d != startingQuickEvery {
		t.Fatalf("look within the first minute in %v, want %v", d, startingQuickEvery)
	}

	f.clock.Advance(31 * time.Second)
	look = f.send(watchMsg{})
	if look == nil {
		t.Fatal("no look after the first minute")
	}
	f.process(look)
	if d := lastLook(); d != startingSlowEvery {
		t.Fatalf("look after the first minute in %v, want %v", d, startingSlowEvery)
	}
}

func TestStartingStopsAtTheLimit(t *testing.T) {
	snap := goldenSnapshot()
	snap.Running = nil
	running := runningEnvelope()
	f := newFixture(t, snap)
	serveStarting(f, snap, func() []byte { return running })
	f.resize(120, 30)
	f.keys("down")
	f.process(f.key("enter"))

	f.clock.Advance(startingLimit - time.Second)
	if p, _ := f.m.selectedProject(); !f.m.isStarting(p) {
		t.Fatal("Starting ended before the limit")
	}
	f.clock.Advance(time.Second)
	if p, _ := f.m.selectedProject(); f.m.isStarting(p) {
		t.Fatal("Starting lasted past the limit")
	}
	if cmd := f.send(watchMsg{}); cmd != nil || f.m.watching {
		t.Error("still looking after the limit")
	}
}

func TestLaunchFailureEndsStartingAtOnce(t *testing.T) {
	snap := goldenSnapshot()
	snap.Running = nil
	f := newFixture(t, snap)
	f.resize(120, 30)
	f.runner.SetHandler(func([]string) ([]byte, []byte, int, error) { return cliFailure("no license"), nil, 1, nil })
	f.keys("down")
	f.process(f.key("enter"))
	if p, _ := f.m.selectedProject(); f.m.isStarting(p) || len(f.m.starting) != 0 {
		t.Fatal("a failed launch left the project Starting")
	}
	if f.m.watching {
		t.Fatal("a failed launch started looking")
	}

	// The next launch works and shows Starting.
	serveStarting(f, snap, func() []byte { return runningEnvelope() })
	f.process(f.key("enter"))
	if p, _ := f.m.selectedProject(); !f.m.isStarting(p) {
		t.Fatal("could not launch again after a failure")
	}
}

func TestClosedAfterRunningIsNotStartingAgain(t *testing.T) {
	snap := goldenSnapshot()
	snap.Running = nil
	running := runningEnvelope()
	f := newFixture(t, snap)
	serveStarting(f, snap, func() []byte { return running })
	f.resize(120, 30)
	f.keys("down")
	f.process(f.key("enter"))

	f.clock.Advance(2 * time.Minute)
	running = runningEnvelope("/home/tester/work/Cinder")
	f.process(f.send(watchMsg{}))
	p, _ := f.m.selectedProject()
	if !p.Running || f.m.isStarting(p) {
		t.Fatalf("the editor did not come up: Running=%v Starting=%v", p.Running, f.m.isStarting(p))
	}

	// Once it has been seen running, closing it shows its age, not Starting.
	running = runningEnvelope()
	f.clock.Advance(10 * time.Second)
	f.process(f.send(tea.FocusMsg{}))
	p, _ = f.m.selectedProject()
	if p.Running || f.m.isStarting(p) {
		t.Fatalf("after the editor closed: Running=%v Starting=%v", p.Running, f.m.isStarting(p))
	}
}
