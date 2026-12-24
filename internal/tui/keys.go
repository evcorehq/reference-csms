package tui

import "charm.land/bubbles/v2/key"

// interruptKey ends the program, also while a field has the focus.
const interruptKey = "ctrl+c"

// keyMap holds the keys of the TUI.
type keyMap struct {
	up, down, left, right key.Binding
	// move and turn stand for the arrows in the help line.
	move, turn, find, clear, quit key.Binding
	// The keys that change the screen.
	fleet, station, open, back key.Binding
	// The keys of the Station screen.
	connector, measurand key.Binding
	// The keys of the Conversation screen. step stands for up and down in
	// the help line, and scroll for more and less.
	talk, step, fold, newest, scroll, more, less key.Binding
	// command opens the command window.
	command key.Binding
	// The keys of the Tokens screen. accept works on every screen.
	tokens, add, change, remove, accept key.Binding
	// The keys of a replay. pause also starts one.
	pause, earlier, later, minuteBack, minuteOn, speed, live key.Binding
	// help opens the window with the keys.
	help key.Binding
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
		quit:  bind("q", "quit", "q", interruptKey),

		turn:    bind("←→", "station", "left"),
		fleet:   bind("1", "fleet", "1"),
		station: bind("2", "station", "2"),
		open:    bind("enter", "open", "enter"),
		back:    bind("esc", "back", "esc"),

		connector: bind("tab", "connector", "tab"),
		measurand: bind("m", "measurand", "m"),

		talk:   bind("3", "conversation", "3"),
		step:   bind("↑↓", "select", "up"),
		fold:   bind("enter", "fold", "enter"),
		newest: bind("end", "newest", "end", "G"),
		scroll: bind("pgup pgdn", "scroll", "pgdown"),
		more:   bind("pgdn", "scroll down", "pgdown"),
		less:   bind("pgup", "scroll up", "pgup"),

		command: bind(":", "command", ":"),

		tokens: bind("4", "tokens", "4"),
		add:    bind("n", "new", "n"),
		change: bind("enter", "change", "enter"),
		remove: bind("d", "delete", "d", "delete"),
		accept: bind("a", "accept idTag", "a"),

		pause:      bind("space", "replay", "space"),
		earlier:    bind("[", "event before", "["),
		later:      bind("]", "event after", "]"),
		minuteBack: bind("{", "minute before", "{"),
		minuteOn:   bind("}", "minute after", "}"),
		speed:      bind("s", "speed", "s"),
		live:       bind("L", "back to live", "L"),

		help: bind("?", "help", "?"),
	}
}
