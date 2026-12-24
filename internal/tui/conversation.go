package tui

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
)

// The sizes of the Conversation screen, in cells.
const (
	// timeWidth is the width of a time of day and the space behind it.
	timeWidth       = 10
	messageMinWidth = 36
	// minFold is the number of MeterValues in a row that fold: the first
	// and the last one stay.
	minFold = 4
)

// talkState is what the user chose on the Conversation screen.
type talkState struct {
	// message is the id of the selected event; empty while the screen
	// follows the newest one.
	message string
	// unfolded holds the runs of MeterValues that show each message.
	unfolded map[string]bool
	// offset is the first line of the message that the panel shows.
	offset int
	// quotes holds the drawn quotes of the spec, because drawing Markdown
	// takes longer than a frame should.
	quotes map[quoteKey]string
}

func newTalkState() talkState {
	return talkState{
		message:  "",
		unfolded: map[string]bool{},
		offset:   0,
		quotes:   map[quoteKey]string{},
	}
}

// turn is one step of a conversation: a message, the MeterValues that are
// folded into one line, or a command.
type turn struct {
	// events is empty for a command.
	events  []*events.Event
	command *sentCommand
	// run is the id of the run of MeterValues that the turn is part of, or
	// empty.
	run string
}

// id returns the id of the command or of the first event.
func (t turn) id() string {
	if t.command != nil {
		return t.command.id
	}

	return t.events[0].GetEventId()
}

// turns returns the conversation with the selected station, oldest first.
func (m *Model) turns() []turn {
	var found []turn

	own := slices.DeleteFunc(
		m.events(),
		func(event *events.Event) bool {
			return event.GetStationId() != m.selected
		},
	)

	for _, sent := range m.commands {
		if sent.station != m.selected || sent.sentAt.After(m.moment()) {
			continue
		}

		later := slices.IndexFunc(own, func(event *events.Event) bool {
			return event.GetReceivedAt().AsTime().After(sent.sentAt)
		})
		if later < 0 {
			later = len(own)
		}

		found = append(found, m.foldRuns(own[:later])...)
		found = append(found, turn{events: nil, command: sent, run: ""})
		own = own[later:]
	}

	return append(found, m.foldRuns(own)...)
}

// foldRuns returns the turns of events, with each run of MeterValues
// folded.
func (m *Model) foldRuns(own []*events.Event) []turn {
	var found []turn

	for start := 0; start < len(own); {
		end := start + 1
		for end < len(own) && sameRun(own[start], own[end]) {
			end++
		}

		found = append(found, m.fold(own[start:end])...)
		start = end
	}

	return found
}

// sameRun tells if two events are both MeterValues.
func sameRun(first, other *events.Event) bool {
	return first.GetMeterValues() != nil && other.GetMeterValues() != nil
}

// fold returns the turns of a run of MeterValues, or of one other event.
func (m *Model) fold(run []*events.Event) []turn {
	if len(run) < minFold {
		return single(run, "")
	}

	// The first event stays the first one while the run grows.
	name := run[0].GetEventId()
	if m.talk.unfolded[name] {
		return single(run, name)
	}

	last := len(run) - 1

	return []turn{
		{events: run[:1], command: nil, run: name},
		{events: run[1:last], command: nil, run: name},
		{events: run[last:], command: nil, run: name},
	}
}

// single returns one turn for each event.
func single(run []*events.Event, name string) []turn {
	found := make([]turn, len(run))
	for index := range run {
		found[index] = turn{
			events: run[index : index+1], command: nil, run: name,
		}
	}

	return found
}

// selectedTurn returns the place of the selected message, or of the turn
// that it is folded into. Without one, it is the newest turn.
func (m *Model) selectedTurn(turns []turn) int {
	found := slices.IndexFunc(turns, func(each turn) bool {
		holds := func(event *events.Event) bool {
			return event.GetEventId() == m.talk.message
		}

		return each.id() == m.talk.message ||
			slices.ContainsFunc(each.events, holds)
	})
	if found < 0 {
		return len(turns) - 1
	}

	return found
}

// pressConversation takes a key of the Conversation screen.
func (m *Model) pressConversation(msg tea.KeyPressMsg) {
	switch {
	case key.Matches(msg, m.keys.back):
		m.screen = stationScreen
	case key.Matches(msg, m.keys.up):
		m.stepTurn(-1)
	case key.Matches(msg, m.keys.down):
		m.stepTurn(1)
	case key.Matches(msg, m.keys.left):
		m.turnStation(-1)
	case key.Matches(msg, m.keys.right):
		m.turnStation(1)
	case key.Matches(msg, m.keys.newest):
		m.selectTurn("")
	case key.Matches(msg, m.keys.fold):
		m.toggleFold()
	default:
		m.scrollMessage(msg)
	}
}

// scrollMessage moves the message panel by a few lines.
func (m *Model) scrollMessage(msg tea.KeyPressMsg) {
	const lines = 5

	switch {
	case key.Matches(msg, m.keys.more):
		m.talk.offset += lines
	case key.Matches(msg, m.keys.less):
		m.talk.offset = max(0, m.talk.offset-lines)
	default:
	}
}

// selectTurn selects the message with the given id; empty is the newest.
func (m *Model) selectTurn(message string) {
	m.talk.message = message
	m.talk.offset = 0
}

// stepTurn selects the turn before or after the selected one. At the last
// one, the screen follows the newest message again.
func (m *Model) stepTurn(step int) {
	turns := m.turns()

	next := m.selectedTurn(turns) + step
	if next < 0 {
		return
	}

	if next >= len(turns)-1 {
		m.selectTurn("")

		return
	}

	m.selectTurn(turns[next].id())
}

// toggleFold shows or hides the messages of the selected run.
func (m *Model) toggleFold() {
	turns := m.turns()
	if len(turns) == 0 {
		return
	}

	selected := turns[m.selectedTurn(turns)]
	if selected.run != "" {
		m.talk.unfolded[selected.run] = !m.talk.unfolded[selected.run]
		m.selectTurn(selected.id())
	}
}

// drawConversation draws the messages of the selected station as a
// sequence diagram, and the selected message beside it.
func (m *Model) drawConversation(width, height int) string {
	turns := m.turns()
	if len(turns) == 0 {
		return panel{
			title: clean(m.selected), note: "", border: m.colors.line,
			lines: []string{
				"", "The TUI no longer keeps the messages of this time.",
			},
		}.render(&m.colors, width, height)
	}

	selected := m.selectedTurn(turns)
	messageWidth := max(messageMinWidth, width*2/5)
	diagramWidth := width - messageWidth

	return lipgloss.JoinHorizontal(
		lipgloss.Top,
		panel{
			title: clean(m.selected), note: strconv.Itoa(selected+1) +
				" of " + strconv.Itoa(len(turns)),
			border: m.colors.line,
			lines: m.diagram(
				turns, selected,
				diagramWidth-frameWidth, height-frameHeight,
			),
		}.render(&m.colors, diagramWidth, height),
		m.messagePanel(turns[selected], messageWidth, height),
	)
}

// diagram draws the turns around the selected one, below the names of the
// two sides.
func (m *Model) diagram(turns []turn, selected, width, height int) []string {
	const headHeight = 1

	lane := width - timeWidth
	left, right := "Charge Point", "Central System"
	head := strings.Repeat(" ", timeWidth) +
		m.colors.strong.Render(spread(left, right, lane))

	// Each turn takes one line or more, so these are always enough.
	from := max(0, selected-height)
	until := min(len(turns), selected+height)

	var lines []string

	top, bottom := 0, 0

	for index := from; index < until; index++ {
		block := m.turnLines(turns[index], lane)
		if index == selected {
			top, bottom = len(lines), len(lines)+len(block)
			for row := range block {
				block[row] = highlight(
					fit(block[row], width), m.colors.selected,
				)
			}
		}

		lines = append(lines, block...)
		lines = append(lines, m.lifelines("", lane))
	}

	room := height - headHeight
	start := (top+bottom)/2 - room/2
	start = max(0, min(start, len(lines)-room))

	return append([]string{head}, lines[start:min(len(lines), start+room)]...)
}

// lifelines returns the lines of the two sides, with text between them.
func (m *Model) lifelines(text string, lane int) string {
	side := paint(m.colors.line, "│")

	return strings.Repeat(" ", timeWidth) + side + fit(text, lane-2) + side
}

// turnLines draws one turn: the request with what it says below it, and the
// answer when it says something.
func (m *Model) turnLines(shown turn, lane int) []string {
	if shown.command != nil {
		return m.sentLines(shown.command, lane)
	}

	first := shown.events[0]
	moment := m.colors.faint.Render(
		fit(clock(first.GetReceivedAt().AsTime()), timeWidth),
	)

	if count := len(shown.events); count > 1 {
		return []string{m.lifelines(m.colors.faint.Render(
			"  ⋮ "+strconv.Itoa(count)+" more MeterValues",
		), lane)}
	}

	told := m.colors.summarize(first)
	detail := m.lifelines(
		"  "+m.colors.faint.Render(strings.Join(told.parts, "  ")), lane,
	)

	if specOf(told.name).section == "" {
		// The connection itself is no message: it has no direction.
		return []string{
			moment + paint(told.ink, centered(told.name, "─", lane)), detail,
		}
	}

	side := paint(m.colors.line, "│")
	lines := []string{
		moment + side +
			paint(told.ink, centered(told.name, "─", lane-3)+"▶") + side,
		detail,
	}

	if len(told.reply) > 0 {
		lines = append(lines, strings.Repeat(" ", timeWidth)+side+
			paint(told.ink, "◀"+centered(
				strings.Join(told.reply, "  "), "╌", lane-3,
			))+side)
	}

	return lines
}

// sentLines draws a command and its answer.
func (m *Model) sentLines(sent *sentCommand, lane int) []string {
	const mostLines = 3

	side := paint(m.colors.line, "│")
	lines := make([]string, 0, mostLines)
	lines = append(
		lines,
		m.colors.faint.Render(fit(clock(sent.sentAt), timeWidth))+side+
			paint(m.colors.accent, "◀"+centered(sent.action, "─", lane-3))+
			side,
		m.lifelines("  "+m.colors.faint.Render(clean(sent.request)), lane),
	)

	answer, ink := clean(sent.response), m.colors.available

	switch {
	case sent.took == 0:
		return lines
	case sent.problem != "":
		answer, ink = "no .conf", m.colors.faulted
	default:
	}

	return append(lines, strings.Repeat(" ", timeWidth)+side+
		paint(ink, centered(answer, "╌", lane-3)+"▶")+side)
}

// centered returns text in the middle of a line of width cells.
func centered(text, line string, width int) string {
	text = fit(text, min(width-2, lipgloss.Width(text)))
	room := width - lipgloss.Width(text) - 2

	return strings.Repeat(line, room/2) + " " + text + " " +
		strings.Repeat(line, room-room/2)
}
