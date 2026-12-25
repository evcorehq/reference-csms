package tui

import (
	"image/color"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The sizes of the command window, in cells.
const (
	windowMaxWidth  = 104
	windowMaxHeight = 28
	// windowMargin is what stays visible of the screen behind the window.
	windowMargin = 2
	// operationWidth fits RemoteStartTransaction and its cursor.
	operationWidth = 25
)

// sentCommand is a command that this program sent, with its answer.
type sentCommand struct {
	id      string
	station string
	action  string
	// request and response are the payloads of the .req and the .conf.
	request, response string
	sentAt            time.Time
	// took is how long the answer took; 0 while there is none.
	took time.Duration
	// problem tells why there is no .conf.
	problem string
}

// answerMsg brings the answer to a command.
type answerMsg struct {
	command  *sentCommand
	response string
	problem  string
	took     time.Duration
}

// commandWindow is the window that sends a command to a Charge Point. The
// user picks an operation, fills in its form and reads the answer.
type commandWindow struct {
	station string
	filter  textinput.Model
	cursor  int
	// form is nil while the user picks an operation.
	form       *huh.Form
	action     string
	parameters []*parameter
	confirmed  bool
	// sent is the command of the last form; nil before that.
	sent *sentCommand
}

// openWindow opens the command window for the selected station. A replay
// ends, because the command goes to the station of now.
func (m *Model) openWindow() tea.Cmd {
	m.goLive()

	_, known := m.state().Station(m.selected)
	if !known {
		return nil
	}

	filter := textinput.New()
	filter.Prompt = "› "
	filter.SetStyles(m.find.Styles())

	m.window = &commandWindow{
		station:    m.selected,
		filter:     filter,
		cursor:     0,
		form:       nil,
		action:     "",
		parameters: nil,
		confirmed:  false,
		sent:       nil,
	}

	return m.window.filter.Focus()
}

// matches returns the operations whose name contains the filter.
func (w *commandWindow) matches() []protoreflect.MethodDescriptor {
	wanted := strings.ToLower(w.filter.Value())

	return slices.DeleteFunc(
		operations(),
		func(operation protoreflect.MethodDescriptor) bool {
			return !strings.Contains(
				strings.ToLower(string(operation.Name())), wanted,
			)
		},
	)
}

// pressWindow takes a key while the window is open.
func (m *Model) pressWindow(msg tea.KeyPressMsg) tea.Cmd {
	window := m.window

	switch {
	case msg.String() == interruptKey:
		return tea.Quit
	case key.Matches(msg, m.keys.back) && window.form == nil &&
		window.sent == nil:
		m.window = nil
	case key.Matches(msg, m.keys.back),
		key.Matches(msg, m.keys.open) && window.sent != nil:
		window.form, window.sent = nil, nil

		return window.filter.Focus()
	case window.form != nil:
		return m.updateForm(msg)
	case window.sent == nil:
		return m.pickOperation(msg)
	default:
	}

	return nil
}

// pickOperation takes a key of the list of operations.
func (m *Model) pickOperation(msg tea.KeyPressMsg) tea.Cmd {
	var cmd tea.Cmd

	window := m.window
	found := window.matches()

	switch msg.String() {
	case "up":
		window.cursor = max(0, window.cursor-1)
	case "down":
		window.cursor = max(0, min(len(found)-1, window.cursor+1))
	case "enter":
		if len(found) > 0 {
			return m.openForm(found[window.cursor])
		}
	default:
		window.filter, cmd = window.filter.Update(msg)
		window.cursor = 0
	}

	return cmd
}

// openForm shows the form of an operation, with the values that the screen
// already knows.
func (m *Model) openForm(operation protoreflect.MethodDescriptor) tea.Cmd {
	window := m.window
	window.action = string(operation.Name())
	window.parameters = parameters(operation)
	window.confirmed = true
	window.filter.Blur()

	fields := make([]huh.Field, 0, len(window.parameters)+1)

	for _, each := range window.parameters {
		each.text = m.knownValue(each)
		fields = append(fields, m.formField(each))
	}

	fields = append(fields, huh.NewConfirm().
		Title("Send "+window.action+" to "+clean(window.station)+"?").
		Affirmative("Send").Negative("Back").
		Value(&window.confirmed))

	width, _ := m.windowSize()
	window.form = huh.NewForm(huh.NewGroup(fields...)).
		WithShowHelp(false).
		WithTheme(huh.ThemeFunc(m.formTheme)).
		WithWidth(width - frameWidth - operationWidth - frameWidth)

	return window.form.Init()
}

// formField returns the form field of a parameter.
//
//nolint:ireturn // Huh takes its fields as this interface
func (m *Model) formField(each *parameter) huh.Field {
	title := m.colors.strong.Render(each.name()) + "  " +
		m.colors.faint.Render(each.hint())

	if names := each.options(); len(names) > 0 {
		options := huh.NewOptions(names...)
		if names[0] == "" {
			options[0].Key = "(not set)"
		}

		return huh.NewSelect[string]().Title(title).
			Options(options...).Value(&each.text)
	}

	return huh.NewInput().Title(title).Prompt("").
		Validate(each.check).Value(&each.text)
}

// knownValue returns the value that a field most likely gets: the shown
// connector and its transaction.
func (m *Model) knownValue(each *parameter) string {
	if names := each.options(); len(names) > 0 {
		return names[0]
	}

	station, _ := m.state().Station(m.window.station)

	connector, found := m.shownConnector(station)
	if !found {
		return ""
	}

	switch {
	case each.name() == "connectorId" && connector.ID > 0:
		return strconv.Itoa(int(connector.ID))
	case each.name() == "transactionId" && connector.Transaction != nil:
		return strconv.Itoa(int(connector.Transaction.ID))
	default:
		return ""
	}
}

// updateForm passes a message to the form. It sends the command when the
// user confirms it.
func (m *Model) updateForm(msg tea.Msg) tea.Cmd {
	window := m.window
	updated, cmd := window.form.Update(msg)

	form, isForm := updated.(*huh.Form)
	if isForm {
		window.form = form
	}

	if window.form.State != huh.StateCompleted {
		return cmd
	}

	window.form = nil
	if !window.confirmed {
		return window.filter.Focus()
	}

	return m.send(window)
}

// send sends the command of the window.
func (m *Model) send(window *commandWindow) tea.Cmd {
	sent := &sentCommand{
		id:       "command " + strconv.Itoa(len(m.commands)+1),
		station:  window.station,
		action:   window.action,
		request:  payload(window.parameters),
		response: "",
		sentAt:   m.now,
		took:     0,
		problem:  "",
	}
	window.sent = sent
	m.commands = append(m.commands, sent)

	return func() tea.Msg {
		start := time.Now()
		answer := answerMsg{command: sent, response: "", problem: "", took: 0}

		response, err := m.operator.command(
			sent.station, sent.action, sent.request,
		)
		if err != nil {
			answer.problem = clean(err.Error())
		}

		answer.response = response
		answer.took = time.Since(start)

		return answer
	}
}

// receiveAnswer records the answer to a command.
func receiveAnswer(msg answerMsg) {
	msg.command.response = msg.response
	msg.command.problem = msg.problem
	msg.command.took = msg.took
}

// windowSize returns the width and the height of the command window.
//
//nolint:revive // the comment names the two results
func (m *Model) windowSize() (int, int) {
	return min(windowMaxWidth, m.width-windowMargin-windowMargin),
		min(windowMaxHeight, m.height-windowMargin)
}

// drawWindow draws the command window over screen.
func (m *Model) drawWindow(screen string) string {
	window := m.window
	width, height := m.windowSize()
	inner := height - frameHeight
	form := width - frameWidth - operationWidth - frameWidth

	content := lipgloss.JoinHorizontal(
		lipgloss.Top,
		block(m.operationLines(), operationWidth, inner),
		block(
			slices.Repeat([]string{paint(m.colors.line, " │ ")}, inner),
			frameWidth, inner,
		),
		block(m.windowLines(form), form, inner),
	)

	section := commandSection(window.action)
	if section != "" && (window.form != nil || window.sent != nil) {
		section = sectionName(section)
	} else {
		section = ""
	}

	return m.drawOver(screen, panel{
		title: "Command to " + clean(window.station), note: section,
		border: m.colors.accent, lines: strings.Split(content, "\n"),
	}, width, height)
}

// drawOver draws a window in the middle of screen, which gets dim.
func (m *Model) drawOver(
	screen string,
	window panel,
	width, height int,
) string {
	drawn := highlight(
		window.render(&m.colors, width, height), m.colors.bar,
	)

	return lipgloss.NewCompositor(
		lipgloss.NewLayer(dimmed(screen, m.colors.line)),
		lipgloss.NewLayer(drawn).
			X((m.width-width)/2).Y((m.height-height)/2).Z(1),
	).Render()
}

// block returns lines as a block of exactly width by height cells.
func block(lines []string, width, height int) string {
	rows := make([]string, height)

	for index := range rows {
		line := ""
		if index < len(lines) {
			line = lines[index]
		}

		rows[index] = fit(line, width)
	}

	return strings.Join(rows, "\n")
}

// operationLines returns the filter and the operations that match it.
func (m *Model) operationLines() []string {
	window := m.window
	found := window.matches()
	lines := make([]string, 0, len(found)+2)
	lines = append(lines, window.filter.View(), "")

	for index, operation := range found {
		name := string(operation.Name())

		switch {
		case index != window.cursor:
			name = "  " + m.colors.plain.Render(name)
		case window.form != nil || window.sent != nil:
			name = m.colors.key.Render("▸ " + name)
		default:
			name = highlight(
				m.colors.key.Render(fit("▸ "+name, operationWidth-1)),
				m.colors.selected,
			)
		}

		lines = append(lines, name)
	}

	return lines
}

// windowLines returns the right side of the window: help, the form with
// its payload, or the answer.
func (m *Model) windowLines(width int) []string {
	window := m.window

	switch {
	case window.sent != nil:
		return append(
			m.commandLines(window.sent, width),
			"", m.keyHint("enter", "another command"),
		)
	case window.form != nil:
		// Huh fills the height of the longest group with empty lines.
		view := strings.TrimRight(window.form.View(), " \n")
		lines := strings.Split(view, "\n")
		lines = append(
			lines, "", m.colors.faint.Render(window.action+".req"),
		)
		lines = append(
			lines, m.jsonLines(payload(window.parameters), width)...,
		)

		return append(
			lines, "", m.keyHint("tab", "next field")+"   "+
				m.keyHint("esc", "back"),
		)
	default:
		return []string{
			"", "",
			m.colors.faint.Render("Type to find an operation."), "",
			m.keyHint("↑↓", "select"),
			m.keyHint("enter", "open"),
			m.keyHint("esc", "close"),
		}
	}
}

// keyHint returns a key and what it does.
func (m *Model) keyHint(name, does string) string {
	return m.colors.key.Render(name) + " " + m.colors.faint.Render(does)
}

// commandLines returns the two payloads of a command.
func (m *Model) commandLines(sent *sentCommand, width int) []string {
	lines := []string{m.colors.title.Render(sent.action + ".req")}
	lines = append(lines, m.jsonLines(sent.request, width)...)
	lines = append(lines, "")

	switch {
	case sent.took == 0:
		return append(lines, m.colors.faint.Render("Waiting for the answer…"))
	case sent.problem != "":
		lines = append(lines, paintBold(m.colors.faulted, "✕ No .conf"))
		wrapped := lipgloss.Wrap(sent.problem, width, " ")

		return append(lines, strings.Split(wrapped, "\n")...)
	default:
		lines = append(lines, m.colors.title.Render(sent.action+".conf")+
			m.colors.faint.Render(
				"  "+strconv.FormatInt(sent.took.Milliseconds(), 10)+" ms",
			))

		return append(lines, m.jsonLines(sent.response, width)...)
	}
}

// jsonName matches the name of a member at the start of a line.
var jsonName = regexp.MustCompile(`^( *)("[^"]*")(:.*)$`)

// jsonLines returns a payload with one member in each line.
func (m *Model) jsonLines(text string, width int) []string {
	lines := strings.Split(
		lipgloss.Wrap(indented(text), width, " "), "\n",
	)

	for index, line := range lines {
		line = clean(line)

		parts := jsonName.FindStringSubmatch(line)
		if parts == nil {
			lines[index] = m.colors.plain.Render(line)

			continue
		}

		lines[index] = parts[1] + paint(m.colors.accent, parts[2]) +
			m.colors.plain.Render(parts[3])
	}

	return lines
}

// formTheme returns the Huh theme with the colors of the screens. The
// terminal decides about dark and light before a form opens.
func (m *Model) formTheme(isDark bool) *huh.Styles {
	styles := huh.ThemeBase(isDark)
	button := lipgloss.NewStyle().Padding(0, 2).MarginRight(1)

	for _, field := range []*huh.FieldStyles{
		&styles.Focused, &styles.Blurred,
	} {
		field.Base = field.Base.BorderForeground(m.colors.accent)
		field.ErrorMessage = field.ErrorMessage.Foreground(m.colors.faulted)
		field.ErrorIndicator = field.ErrorIndicator.
			Foreground(m.colors.faulted)
		field.Title = m.colors.strong
		field.SelectSelector = m.colors.key.SetString("▸ ")
		field.Option = m.colors.plain
		field.SelectedOption = m.colors.key
		field.TextInput.Text = m.colors.plain
		field.FocusedButton = button.Inherit(m.colors.active)
		field.BlurredButton = button.Inherit(m.colors.faint)
	}

	styles.FieldSeparator = lipgloss.NewStyle().SetString("\n")

	return styles
}

// dimmed returns block with every cell in one color, so that a window over
// it stands out.
func dimmed(content string, ink color.Color) string {
	width, height := lipgloss.Size(content)
	canvas := lipgloss.NewCanvas(width, height)
	canvas.Compose(lipgloss.NewLayer(content))

	for row := range height {
		for column := range width {
			if cell := canvas.CellAt(column, row); cell != nil {
				cell.Style.Fg, cell.Style.Bg = ink, nil
			}
		}
	}

	return canvas.Render()
}
