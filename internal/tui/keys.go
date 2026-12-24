package tui

import "charm.land/bubbles/v2/key"

// keyMap holds the keys of the TUI.
type keyMap struct {
	up, down, left, right key.Binding
	// move and turn stand for the arrows in the help line.
	move, turn, find, clear, quit key.Binding
	// The keys that change the screen.
	fleet, station, open, back key.Binding
	// The keys of the Station screen.
	connector, measurand key.Binding
}

func newKeyMap() keyMap {
	bind := func(help, does string, keys ...string) key.Binding {
		return key.NewBinding(key.WithKeys(keys...), key.WithHelp(help, does))
	}

	return keyMap{
		up:    bind("↑", "up", "up", "k"),
		down:  bind("↓", "down", "down", "j"),
		left:  bind("←", "left", "left", "h"),
		right: bind("→", "right", "right", "l"),
		move:  bind("↑↓←→", "select", "up"),
		find:  bind("/", "find", "/"),
		clear: bind("esc", "show all", "esc"),
		quit:  bind("q", "quit", "q", "ctrl+c"),

		turn:    bind("←→", "station", "left"),
		fleet:   bind("1", "fleet", "1"),
		station: bind("2", "station", "2"),
		open:    bind("enter", "open", "enter"),
		back:    bind("esc", "fleet", "esc"),

		connector: bind("tab", "connector", "tab"),
		measurand: bind("m", "measurand", "m"),
	}
}
