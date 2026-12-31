package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

// command is one thing the user can do. Keys, buttons, the menu, the footer
// and the help all read this table, so an action has one name and one key
// everywhere.
type command struct {
	id    string
	label string // menu, buttons and help
	hint  string // footer
	keys  key.Binding
	// project commands act on the selected project.
	project bool
}

func bind(shown string, keys ...string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(shown, ""))
}

const (
	cmdLaunch   = "launch"
	cmdSolution = "solution"
	cmdFolder   = "folder"
	cmdFavorite = "favorite"
	cmdRemove   = "remove"
	cmdClose    = "close"
	cmdMenu     = "menu"
	cmdSearch   = "search"
	cmdAdd      = "add"
	cmdRefresh  = "refresh"
	cmdSwitch   = "switch"
	cmdDetails  = "details"
	cmdProjects = "projects"
	cmdEditors  = "editors"
	cmdHelp     = "help"
	cmdQuit     = "quit"
)

var commands = []command{
	{id: cmdLaunch, label: "Launch", keys: bind("enter", "enter"), project: true},
	{id: cmdFolder, label: "Folder", hint: "folder", keys: bind("e", "e"), project: true},
	{id: cmdSolution, label: "Solution", hint: "solution", keys: bind("s", "s"), project: true},
	{id: cmdFavorite, label: "Add to favorites", keys: bind("f", "f"), project: true},
	{id: cmdRemove, label: "Remove from Hub...", keys: bind("d", "d", "delete"), project: true},
	{id: cmdClose, label: "Close editor", project: true},
	{id: cmdMenu, label: "More actions", hint: "more actions", keys: bind("m", "m", "shift+f10"), project: true},
	{id: cmdSearch, label: "Search projects", hint: "search", keys: bind("/", "/", "ctrl+f")},
	{id: cmdAdd, label: "Add project", keys: bind("a", "a")},
	{id: cmdRefresh, label: "Refresh", keys: bind("r", "r", "f5")},
	{id: cmdSwitch, label: "Switch tab", hint: "switch tab", keys: bind("tab", "tab", "shift+tab")},
	{id: cmdDetails, label: "Show or hide details", keys: bind("i", "i")},
	{id: cmdProjects, keys: bind("1", "1")},
	{id: cmdEditors, keys: bind("2", "2")},
	{id: cmdHelp, label: "Help", hint: "help", keys: bind("?", "?")},
	{id: cmdQuit, label: "Quit", hint: "quit", keys: bind("q", "q")},
}

func lookup(id string) command {
	for _, c := range commands {
		if c.id == id {
			return c
		}
	}
	return command{}
}

func (c command) shown() string { return c.keys.Help().Key }

// launchLabel names what launching a project does in its present state.
func (m Model) launchLabel(p core.Project) string {
	switch {
	case p.Missing:
	case p.Running:
		return "Switch to"
	case m.snap.EditorMissing(p):
		return "Install editor"
	}
	return lookup(cmdLaunch).label
}

// enterHint is the footer's word for Enter on a project.
func (m Model) enterHint(p core.Project) string {
	switch {
	case p.Missing:
		return "remove from Hub"
	case p.Running:
		return "switch to editor"
	}
	return strings.ToLower(m.launchLabel(p))
}

// menuItems lists the actions for one project, most used first.
func (m Model) menuItems(p core.Project) []ui.MenuItem {
	item := func(id string) ui.MenuItem {
		c := lookup(id)
		return ui.MenuItem{ID: id, Label: c.label, Key: c.shown()}
	}
	launch, solution, folder := item(cmdLaunch), item(cmdSolution), item(cmdFolder)
	launch.Label, launch.Disabled = m.launchLabel(p), p.Missing || m.isStarting(p)
	solution.Disabled = !p.HasSolution
	folder.Disabled = p.Missing
	favorite := item(cmdFavorite)
	if p.IsFavorite {
		favorite.Label = "Remove from favorites"
	}
	remove := item(cmdRemove)
	remove.Danger = true

	items := []ui.MenuItem{launch, folder, solution}
	if p.Running {
		items = append(items, item(cmdClose))
	}
	return append(items, ui.MenuItem{}, favorite, ui.MenuItem{}, remove)
}
