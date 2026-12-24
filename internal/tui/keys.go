package tui

import "charm.land/bubbles/v2/key"

// keyMap holds the keys of the TUI.
type keyMap struct {
	up, down, left, right key.Binding
	// move stands for the four keys above in the help line.
	move, find, clear, quit key.Binding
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
	}
}
