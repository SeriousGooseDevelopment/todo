package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

type command struct{ name, about string }

var commands = []command{
	{"find", "Search every task"},
	{"today", "Due today, overdue or finished today"},
	{"week", "Due in the next 7 days"},
	{"all", "Everything, finished tasks too"},
	{"done", "Finished tasks"},
	{"theme", "Change the accent color"},
	{"help", "Shortcuts and how to write tasks"},
	{"quit", "Close todo"},
}

func (m *Model) menuOpen() bool {
	return m.mode == modeList && strings.HasPrefix(m.input.Value(), "/")
}

// menuItems are the commands that fit what was typed after the slash. Matches
// on the name come before matches on the description.
func (m *Model) menuItems() []command {
	q := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(m.input.Value(), "/")))
	var first, second, third []command
	for _, c := range commands {
		switch {
		case strings.HasPrefix(c.name, q):
			first = append(first, c)
		case strings.Contains(c.name, q):
			second = append(second, c)
		case len(q) > 2 && strings.Contains(strings.ToLower(c.about), q):
			third = append(third, c)
		}
	}
	return append(append(first, second...), third...)
}

func (m *Model) menuKey(k string, msg tea.KeyPressMsg) tea.Cmd {
	items := m.menuItems()
	switch k {
	case "up", "down":
		if n := len(items); n > 0 {
			step := 1
			if k == "up" {
				step = -1
			}
			m.menuCursor = (m.menuCursor + step + n) % n
		}
		return nil
	case "tab":
		if m.menuCursor < len(items) {
			m.input.SetValue("/" + items[m.menuCursor].name)
			m.input.CursorEnd()
			m.menuCursor = 0
		}
		return nil
	case "esc":
		m.setMode(modeList, "")
		return nil
	case "enter":
		if m.menuCursor >= len(items) {
			m.say(true, "No such command")
			return nil
		}
		return m.run(items[m.menuCursor].name)
	}
	return m.typeInto(msg)
}

func (m *Model) run(name string) tea.Cmd {
	show := func(v view) {
		m.view, m.filter = v, ""
		clear(m.completing) // the new view starts out settled
		m.rows, m.cursor, m.offset = nil, 0, 0
	}
	next := modeList
	switch name {
	case "find":
		m.filter = ""
		next = modeFind
	case "today":
		show(viewToday)
	case "week":
		show(viewWeek)
	case "all":
		show(viewAll)
	case "done":
		show(viewDone)
	case "theme":
		next = modeTheme
	case "help":
		next, m.helpOffset = modeHelp, 0
	case "quit":
		return tea.Quit
	}
	m.setMode(next, "")
	return nil
}
