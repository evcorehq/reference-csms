package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// The sizes of the window with the keys, in cells.
const (
	helpColumnWidth = 34
	helpKeyWidth    = 12
)

// keyGroup is the keys of a screen, or of all of them.
type keyGroup struct {
	name string
	keys []key.Binding
}

// toggleHelp opens the window with the keys. Any key closes it, but the
// interrupt key also ends the program.
func (m *Model) toggleHelp(msg tea.KeyPressMsg) bool {
	if !m.showsHelp && !key.Matches(msg, m.keys.help) {
		return false
	}

	m.showsHelp = !m.showsHelp

	return msg.String() != interruptKey
}

// drawHelp draws the window with the keys over screen.
func (m *Model) drawHelp(screen string) string {
	keys := &m.keys
	left := m.helpColumn(
		keyGroup{"Every screen", []key.Binding{
			keys.fleet, keys.station, keys.talk, keys.tokens,
			keys.command, keys.accept, keys.back, keys.quit,
		}},
		keyGroup{"Replay", []key.Binding{
			keys.pause, keys.earlier, keys.later, keys.minuteBack,
			keys.minuteOn, keys.speed, keys.live,
		}},
	)
	right := m.helpColumn(
		keyGroup{"Fleet", []key.Binding{keys.move, keys.open, keys.find}},
		keyGroup{"Station", []key.Binding{
			keys.turn, keys.connector, keys.measurand,
		}},
		keyGroup{"Conversation", []key.Binding{
			keys.step, keys.fold, keys.newest, keys.scroll,
		}},
		keyGroup{"Tokens", []key.Binding{
			keys.add, keys.change, keys.remove,
		}},
	)
	lines := strings.Split(
		lipgloss.JoinHorizontal(lipgloss.Top, left, right), "\n",
	)

	return m.drawOver(screen, panel{
		title: "Keys", note: "any key closes", border: m.colors.accent,
		lines: lines,
	}, helpColumnWidth+helpColumnWidth+frameWidth, len(lines)+frameHeight)
}

// helpColumn returns groups of keys below each other.
func (m *Model) helpColumn(groups ...keyGroup) string {
	var lines []string

	for _, group := range groups {
		lines = append(lines, fit(
			m.colors.strong.Render(group.name), helpColumnWidth,
		))

		for _, binding := range group.keys {
			told := binding.Help()
			lines = append(lines, fit(
				"  "+m.colors.key.Render(fit(told.Key, helpKeyWidth))+
					m.colors.plain.Render(told.Desc),
				helpColumnWidth,
			))
		}
	}

	return strings.Join(lines, "\n")
}
