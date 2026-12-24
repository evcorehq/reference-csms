package tui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/reference-csms/fleet"
	"google.golang.org/grpc/status"
)

const (
	// maxEvents is the number of events that the TUI keeps.
	maxEvents = 20000
	// minWidth and minHeight are the smallest terminal the screens fit.
	minWidth  = 80
	minHeight = 24
	// newEventAge is how old an event is that still flashes its card.
	newEventAge = 5 * time.Second
	// barHeight is the height of the header and of the footer.
	barHeight = 1
)

// tickMsg tells that a second passed, for the clock and the graphs.
type tickMsg time.Time

// linkState is the state of the stream of events.
type linkState int

const (
	linkOpening linkState = iota
	linkLive
	linkLost
)

// screenID names a screen.
type screenID int

const (
	fleetScreen screenID = iota
	stationScreen
	conversationScreen
	tokensScreen
)

// Model is the Bubble Tea model of the TUI. Build it with [NewModel].
type Model struct {
	stream   *Stream
	operator *Operator
	engine   string
	log      *fleet.Log
	// replay is the moment of the past that the screens show, or nil.
	replay *replay
	motion motion
	now    time.Time

	link      linkState
	linkError string

	width, height int
	colors        theme
	keys          keyMap
	help          help.Model

	// find is the text that the station ids on the Fleet screen contain.
	find textinput.Model
	// selected is the id of the selected station.
	selected string

	screen screenID
	// connector is the connector on the Station screen. When the station
	// has no such connector, the screen picks one.
	connector int32
	// quantity is what the graph of the Station screen shows. When the
	// connector has no samples of it, the screen picks one.
	quantity fleet.Quantity

	talk talkState

	// window is the open command window, or nil.
	window *commandWindow
	// commands holds the commands that this program sent, oldest first.
	commands []*sentCommand

	tokens tokenState

	// showsHelp tells that the window with the keys is open.
	showsHelp bool
}

// NewModel returns the model that shows the events of stream and sends
// commands through operator. engine is the address that the header names,
// and now is the time at the start.
func NewModel(
	stream *Stream,
	operator *Operator,
	engine string,
	now time.Time,
) *Model {
	find := textinput.New()
	find.Prompt = ""

	model := &Model{
		stream:    stream,
		operator:  operator,
		engine:    engine,
		log:       fleet.NewLog(maxEvents),
		replay:    nil,
		motion:    newMotion(),
		now:       now,
		link:      linkOpening,
		linkError: "",
		width:     0,
		height:    0,
		colors:    newTheme(true),
		keys:      newKeyMap(),
		help:      help.New(),
		find:      find,
		selected:  "",
		screen:    fleetScreen,
		connector: noConnector,
		quantity:  anyQuantity(),
		talk:      newTalkState(),
		window:    nil,
		commands:  nil,
		tokens:    newTokenState(),
		showsHelp: false,
	}
	model.setTheme(true)

	return model
}

// Init starts the clock, asks for the background color of the terminal and
// waits for the first event.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, m.stream.next, tick())
}

// tick waits for the next second.
func tick() tea.Cmd {
	return tea.Every(time.Second, func(at time.Time) tea.Msg {
		return tickMsg(at)
	})
}

// Update takes one message: news of the stream, the clock, the terminal or
// a key.
//
//nolint:ireturn // tea.Model asks for this signature
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.take(msg)

	return m, tea.Batch(cmd, m.animate())
}

// View draws the screen.
func (m *Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.WindowTitle = "reference CSMS"

	return view
}

// take changes the model for one message.
func (m *Model) take(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case eventsMsg:
		m.receive(msg)

		return m.stream.next
	case linkMsg:
		m.setLink(msg.problem)

		return m.stream.next
	case tickMsg:
		m.now = time.Time(msg)

		return tea.Batch(tick(), m.refreshTokens())
	case frameMsg:
		m.motion.step()
	case playMsg:
		return m.play(msg)
	case answerMsg:
		receiveAnswer(msg)
	case tokensMsg:
		m.receiveTokens(msg)
	default:
		return m.takeInput(msg)
	}

	return nil
}

// takeInput changes the model for a message of the terminal.
func (m *Model) takeInput(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.setTheme(msg.IsDark())
	case tea.KeyPressMsg:
		cmd := m.press(msg)

		return tea.Batch(cmd, m.refreshTokens())
	default:
		return m.passOn(msg)
	}

	return nil
}

// passOn gives a message of a component, such as the blink of a cursor, to
// the one that has the focus.
func (m *Model) passOn(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd

	switch {
	case m.tokens.form != nil:
		return m.updateTokenForm(msg)
	case m.window != nil && m.window.form != nil:
		return m.updateForm(msg)
	case m.window != nil:
		m.window.filter, cmd = m.window.filter.Update(msg)
	default:
		m.find, cmd = m.find.Update(msg)
	}

	return cmd
}

// receive adds events and selects the first station when none is selected.
func (m *Model) receive(batch eventsMsg) {
	for _, event := range batch {
		if m.log.Append(event) && m.replay == nil &&
			m.now.Sub(event.GetReceivedAt().AsTime()) < newEventAge {
			m.flash(event)
		}
	}

	if m.replay == nil {
		m.keepSelection()

		return
	}

	m.followLog()
}

// setLink records that the stream opened or broke.
func (m *Model) setLink(problem *status.Status) {
	if problem == nil {
		m.link, m.linkError = linkLive, ""

		return
	}

	m.link = linkLost
	m.linkError = clean(problem.Message())
}

// setTheme picks the colors for a dark or a light terminal.
func (m *Model) setTheme(isDark bool) {
	m.colors = newTheme(isDark)
	m.help.Styles.ShortKey = m.colors.key
	m.help.Styles.ShortDesc = m.colors.faint
	m.help.Styles.ShortSeparator = m.colors.faint
	m.help.Styles.Ellipsis = m.colors.faint
	m.help.ShortSeparator = "   "

	styles := textinput.DefaultStyles(isDark)
	styles.Focused.Text = m.colors.plain
	m.find.SetStyles(styles)
	clear(m.talk.quotes)
}

// press takes a key. While the find field has the focus, the keys go to it.
func (m *Model) press(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case m.window != nil:
		return m.pressWindow(msg)
	case m.tokens.form != nil:
		return m.pressTokenForm(msg)
	case m.find.Focused():
		return m.pressFind(msg)
	default:
		return m.pressAny(msg)
	}
}

// pressAny takes a key that works on every screen, or passes it to the
// screen.
func (m *Model) pressAny(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case m.toggleHelp(msg):
		return nil
	case key.Matches(msg, m.keys.quit):
		return tea.Quit
	case key.Matches(msg, m.keys.command):
		return m.openWindow()
	case key.Matches(msg, m.keys.accept):
		return m.acceptRefused()
	case m.goTo(msg):
		return nil
	case m.isReplayKey(msg):
		return m.pressReplay(msg)
	default:
		return m.pressScreen(msg)
	}
}

// pressScreen passes a key to the screen.
func (m *Model) pressScreen(msg tea.KeyPressMsg) tea.Cmd {
	switch m.screen {
	case stationScreen:
		m.pressStation(msg)
	case conversationScreen:
		m.pressConversation(msg)
	case tokensScreen:
		return m.pressTokens(msg)
	case fleetScreen:
		return m.pressFleet(msg)
	default:
	}

	return nil
}

// goTo changes the screen when the key has the number of one.
func (m *Model) goTo(msg tea.KeyPressMsg) bool {
	switch {
	case key.Matches(msg, m.keys.fleet):
		m.screen = fleetScreen
	case key.Matches(msg, m.keys.station):
		m.screen = stationScreen
	case key.Matches(msg, m.keys.talk):
		m.screen = conversationScreen
	case key.Matches(msg, m.keys.tokens):
		m.screen = tokensScreen
	default:
		return false
	}

	return true
}

// pressFleet takes a key of the Fleet screen.
func (m *Model) pressFleet(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.find):
		return m.find.Focus()
	case key.Matches(msg, m.keys.clear):
		m.find.Reset()
		m.keepSelection()
	case key.Matches(msg, m.keys.open):
		m.screen = stationScreen
	default:
		m.moveSelection(msg)
	}

	return nil
}

// pressFind takes a key of the find field: enter keeps the text, esc drops
// it.
func (m *Model) pressFind(msg tea.KeyPressMsg) tea.Cmd {
	var cmd tea.Cmd

	switch msg.String() {
	case interruptKey:
		return tea.Quit
	case "enter":
		m.find.Blur()
	case "esc":
		m.find.Blur()
		m.find.Reset()
	default:
		m.find, cmd = m.find.Update(msg)
	}

	m.keepSelection()

	return cmd
}

// render returns the whole screen as text.
func (m *Model) render() string {
	if m.width == 0 {
		return ""
	}

	if m.width < minWidth || m.height < minHeight {
		return lipgloss.Place(
			m.width, m.height, lipgloss.Center, lipgloss.Center,
			fit("Make the terminal 80 by 24 or larger.", m.width),
		)
	}

	screen := strings.Join([]string{
		m.header(),
		m.body(m.width, m.height-barHeight-barHeight),
		m.footer(),
	}, "\n")

	switch {
	case m.window != nil:
		return m.drawWindow(screen)
	case m.tokens.form != nil:
		return m.drawTokenForm(screen)
	case m.showsHelp:
		return m.drawHelp(screen)
	default:
		return screen
	}
}

// body draws the screen between the header and the footer.
func (m *Model) body(width, height int) string {
	station, known := m.state().Station(m.selected)

	switch {
	case m.screen == tokensScreen:
		return m.drawTokens(width, height)
	case !known, m.screen == fleetScreen:
		return m.drawFleet(width, height)
	case m.screen == stationScreen:
		return m.drawStation(station, width, height)
	default:
		return m.drawConversation(width, height)
	}
}

// tabs returns the names of the screens.
func (m *Model) tabs() string {
	names := []string{"1 Fleet", "2 Station", "3 Conversation", "4 Tokens"}
	for index, name := range names {
		style := m.colors.faint
		if screenID(index) == m.screen {
			style = m.colors.active
		}

		names[index] = style.Render(" " + name + " ")
	}

	return strings.Join(names, "")
}

// header returns the name, the screens, the engine and the state of the
// stream.
func (m *Model) header() string {
	left := " " + m.colors.title.Render("⚡ reference CSMS") + "  "
	tabs := m.tabs()
	now := "  " + m.colors.strong.Render(clock(m.moment())) + " "
	right := m.linkText(" engine "+clean(m.engine)+"  ") + now

	// A narrow terminal has no room for the address and the whole name.
	if lipgloss.Width(left+tabs+right) > m.width {
		left = " " + m.colors.title.Render("⚡ CSMS") + "  "
		right = m.linkText(" ") + now
	}

	return highlight(spread(left+tabs, right, m.width), m.colors.bar)
}

// linkText returns the state of the stream, with about between its symbol
// and its name.
func (m *Model) linkText(about string) string {
	about = m.colors.faint.Render(about)

	if m.replay != nil {
		return m.replay.text(&m.colors, about)
	}

	switch m.link {
	case linkLive:
		return paint(m.colors.available, "●") + about +
			m.colors.strong.Render("live")
	case linkLost:
		return paint(m.colors.faulted, "✕") + about +
			paintBold(m.colors.faulted, "retrying")
	case linkOpening:
		fallthrough
	default:
		return paint(m.colors.waiting, "◌") + about +
			m.colors.faint.Render("connecting")
	}
}

// footer returns the keys that work now, or the find field.
func (m *Model) footer() string {
	line := " "

	switch {
	case m.find.Focused():
		line += m.colors.key.Render("find ") + m.find.View() +
			m.colors.faint.Render("  enter keep   esc show all")
	case m.replay != nil:
		line += m.timeline(m.width - 1)
	case m.screen == stationScreen:
		line += m.help.ShortHelpView([]key.Binding{
			m.keys.turn, m.keys.connector, m.keys.measurand,
			m.keys.command, m.keys.back, m.keys.help,
		})
	case m.screen == tokensScreen:
		line += m.help.ShortHelpView([]key.Binding{
			m.keys.step, m.keys.add, m.keys.change, m.keys.remove,
			m.keys.accept, m.keys.help, m.keys.quit,
		})
	case m.screen == conversationScreen:
		line += m.help.ShortHelpView([]key.Binding{
			m.keys.step, m.keys.turn, m.keys.fold, m.keys.command,
			m.keys.back, m.keys.help, m.keys.quit,
		})
	case m.find.Value() != "":
		line += m.help.ShortHelpView([]key.Binding{
			m.keys.move, m.keys.open, m.keys.find, m.keys.clear,
			m.keys.quit,
		}) + m.colors.faint.Render("   only ") +
			m.colors.strong.Render(clean(m.find.Value()))
	default:
		line += m.help.ShortHelpView([]key.Binding{
			m.keys.move, m.keys.open, m.keys.command, m.keys.find,
			m.keys.pause, m.keys.help, m.keys.quit,
		})
	}

	return highlight(fit(line, m.width), m.colors.bar)
}
