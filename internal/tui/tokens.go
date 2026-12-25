package tui

import (
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/token"
	"github.com/evcorehq/reference-csms/tokenapi"
)

// The sizes of the Tokens screen, in cells.
const (
	selectionWidth   = 2
	tokenIDWidth     = 22
	tokenStatusWidth = 10
	lastWidth        = 18
	refusedMinWidth  = 36
	tokenFormWidth   = 60
)

// tokensMaxAge is how old the token table gets on the Tokens screen.
// Another program can change it at any time.
const tokensMaxAge = 5 * time.Second

// acceptedTag is the status of an idTag that the Decider accepted.
const acceptedTag = types.AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED

// tokenState is the token table and what the user does with it.
type tokenState struct {
	table []tokenapi.Token
	// problem tells why the last request failed.
	problem  string
	loadedAt time.Time
	// isLoading tells that a request is under way.
	isLoading bool
	// selected is the id of the selected token.
	selected string
	// form is the open form, or nil.
	form *tokenForm
}

func newTokenState() tokenState {
	return tokenState{
		table: nil, problem: "", loadedAt: time.Time{}, isLoading: false,
		selected: "", form: nil,
	}
}

// tokenForm is a form that adds, changes or deletes a token.
type tokenForm struct {
	form      *huh.Form
	title     string
	token     tokenapi.Token
	isDelete  bool
	confirmed bool
}

// tokensMsg brings the token table, or tells why there is none.
type tokensMsg struct {
	table   []tokenapi.Token
	problem string
}

// refreshTokens reads the token table when the Tokens screen shows an old
// one.
func (m *Model) refreshTokens() tea.Cmd {
	if m.screen != tokensScreen || m.tokens.isLoading ||
		m.now.Sub(m.tokens.loadedAt) < tokensMaxAge {
		return nil
	}

	return m.withTokens(func() error { return nil })
}

// withTokens runs change and then reads the token table.
func (m *Model) withTokens(change func() error) tea.Cmd {
	m.tokens.isLoading = true

	return func() tea.Msg {
		err := change()
		if err != nil {
			return tokensMsg{table: nil, problem: clean(err.Error())}
		}

		table, err := m.operator.tokens()
		if err != nil {
			return tokensMsg{table: nil, problem: clean(err.Error())}
		}

		return tokensMsg{table: table, problem: ""}
	}
}

// receiveTokens takes the token table. After a problem, the old one stays.
func (m *Model) receiveTokens(msg tokensMsg) {
	m.tokens.isLoading = false
	m.tokens.loadedAt = m.now
	m.tokens.problem = msg.problem

	if msg.problem == "" {
		m.tokens.table = msg.table
	}

	if m.selectedToken() < 0 && len(m.tokens.table) > 0 {
		m.tokens.selected = m.tokens.table[0].ID
	}
}

// selectedToken returns the place of the selected token, or -1.
func (m *Model) selectedToken() int {
	return findToken(m.tokens.table, m.tokens.selected)
}

// findToken returns the place of the token with the given id, or -1. An
// idTag is case insensitive (OCPP 1.6, section 7.28).
func findToken(table []tokenapi.Token, tokenID string) int {
	return slices.IndexFunc(table, func(each tokenapi.Token) bool {
		return strings.EqualFold(each.ID, tokenID)
	})
}

// pressTokens takes a key of the Tokens screen.
func (m *Model) pressTokens(msg tea.KeyPressMsg) tea.Cmd {
	place := m.selectedToken()

	switch {
	case key.Matches(msg, m.keys.back):
		m.screen = fleetScreen
	case key.Matches(msg, m.keys.add):
		return m.openTokenForm("New token", tokenapi.Token{
			ID: "", Status: token.StatusAccepted.String(), GroupID: "",
			Balance: "", Tariff: nil, EnergyTransfer: nil,
		})
	case place < 0:
	case key.Matches(msg, m.keys.up):
		m.tokens.selected = m.tokens.table[max(0, place-1)].ID
	case key.Matches(msg, m.keys.down):
		last := len(m.tokens.table) - 1
		m.tokens.selected = m.tokens.table[min(last, place+1)].ID
	case key.Matches(msg, m.keys.change):
		return m.openTokenForm("Change token", m.tokens.table[place])
	case key.Matches(msg, m.keys.remove):
		return m.openDeleteForm(m.tokens.table[place])
	default:
	}

	return nil
}

// acceptRefused opens the form that accepts the idTag of the newest refused
// transaction. A replay ends, because the token table is the one of now.
func (m *Model) acceptRefused() tea.Cmd {
	m.goLive()

	refused := m.refusedTags()
	if len(refused) == 0 {
		return nil
	}

	return m.openTokenForm("Accept idTag", tokenapi.Token{
		ID:      refused[0].GetStartTransaction().GetIdTag(),
		Status:  token.StatusAccepted.String(),
		GroupID: "",

		Balance: "", Tariff: nil, EnergyTransfer: nil,
	})
}

// openTokenForm opens a form with the values of wanted.
func (m *Model) openTokenForm(title string, wanted tokenapi.Token) tea.Cmd {
	opened := &tokenForm{
		form: nil, title: title, token: wanted, isDelete: false,
		confirmed: true,
	}
	status := huh.NewSelect[string]().
		Title(m.colors.strong.Render("Status")).
		Options(huh.NewOptions(
			token.StatusAccepted.String(), token.StatusBlocked.String(),
			token.StatusExpired.String(), token.StatusInvalid.String(),
		)...).
		Value(&opened.token.Status)
	fields := []huh.Field{status, confirmField("Save", &opened.confirmed)}

	if wanted.ID == "" {
		tokenID := huh.NewInput().Prompt("").
			Title(m.colors.strong.Render("idTag")).
			Validate(func(text string) error {
				_, err := token.NewID(text)

				//nolint:wrapcheck // the form shows the error as it is
				return err
			}).
			Value(&opened.token.ID)
		fields = slices.Insert(fields, 0, huh.Field(tokenID))
	}

	return m.showTokenForm(opened, fields)
}

// openDeleteForm asks before it deletes a token.
func (m *Model) openDeleteForm(wanted tokenapi.Token) tea.Cmd {
	opened := &tokenForm{
		form: nil, title: "Delete token", token: wanted, isDelete: true,
		confirmed: false,
	}

	return m.showTokenForm(opened, []huh.Field{
		confirmField("Delete", &opened.confirmed),
	})
}

// confirmField returns the last field of a form: do it, or go back.
//
//nolint:ireturn // Huh takes its fields as this interface
func confirmField(does string, confirmed *bool) huh.Field {
	return huh.NewConfirm().Title(" ").
		Affirmative(does).Negative("Back").Value(confirmed)
}

// showTokenForm shows a form with the given fields.
func (m *Model) showTokenForm(opened *tokenForm, fields []huh.Field) tea.Cmd {
	opened.form = huh.NewForm(huh.NewGroup(fields...)).
		WithShowHelp(false).
		WithTheme(huh.ThemeFunc(m.formTheme)).
		WithWidth(tokenFormWidth - frameWidth)
	m.tokens.form = opened

	return opened.form.Init()
}

// pressTokenForm takes a key while a form is open.
func (m *Model) pressTokenForm(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case msg.String() == interruptKey:
		return tea.Quit
	case key.Matches(msg, m.keys.back):
		m.tokens.form = nil

		return nil
	default:
		return m.updateTokenForm(msg)
	}
}

// updateTokenForm passes a message to the form. It changes the token table
// when the user confirms it.
func (m *Model) updateTokenForm(msg tea.Msg) tea.Cmd {
	opened := m.tokens.form
	updated, cmd := opened.form.Update(msg)

	form, isForm := updated.(*huh.Form)
	if isForm {
		opened.form = form
	}

	if opened.form.State != huh.StateCompleted {
		return cmd
	}

	m.tokens.form = nil

	if !opened.confirmed {
		return nil
	}

	m.screen = tokensScreen
	m.tokens.selected = opened.token.ID

	return m.withTokens(func() error {
		if opened.isDelete {
			return m.operator.deleteToken(opened.token.ID)
		}

		return m.operator.putToken(opened.token)
	})
}

// refusedTags returns the newest StartTransaction of each idTag that the
// token table did not accept and does not accept now, newest first.
func (m *Model) refusedTags() []*events.Event {
	var found []*events.Event

	seen := map[string]bool{}

	for _, event := range slices.Backward(m.events()) {
		start := event.GetStartTransaction()
		idTag := strings.ToLower(start.GetIdTag())

		if start == nil || seen[idTag] {
			continue
		}

		seen[idTag] = true

		if start.GetIdTagInfo().GetStatus() != acceptedTag &&
			!m.isAccepted(idTag) {
			found = append(found, event)
		}
	}

	return found
}

// isAccepted tells if the token table accepts an idTag now.
func (m *Model) isAccepted(idTag string) bool {
	place := findToken(m.tokens.table, idTag)

	return place >= 0 &&
		m.tokens.table[place].Status == token.StatusAccepted.String()
}

// drawTokens draws the token table, and beside it the idTags that were
// refused.
func (m *Model) drawTokens(width, height int) string {
	refusedWidth := max(refusedMinWidth, width*2/5)
	tableWidth := width - refusedWidth

	return lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.tokenPanel(tableWidth, height).
			render(&m.colors, tableWidth, height),
		m.refusedPanel(refusedWidth).
			render(&m.colors, refusedWidth, height),
	)
}

// tokenPanel returns the tokens around the selected one.
func (m *Model) tokenPanel(width, height int) panel {
	// The names of the columns, and the problem with an empty line.
	const others = 3

	place := m.selectedToken()
	room := height - frameHeight - others
	first := max(0, min(place-room/2, len(m.tokens.table)-room))
	last := min(len(m.tokens.table), first+room)
	lines := make([]string, 0, height)
	// A narrow terminal has no room for the last transactions.
	hasLast := width-frameWidth >=
		selectionWidth+tokenIDWidth+tokenStatusWidth+lastWidth
	lastTitle := ""

	if hasLast {
		lastTitle = "Last transaction"
	}

	if m.tokens.problem != "" {
		lines = append(
			lines, paintBold(m.colors.faulted, "✕ ")+m.tokens.problem, "",
		)
	}

	lines = append(lines, m.colors.faint.Render(
		"  "+fit("idTag", tokenIDWidth)+fit("Status", tokenStatusWidth)+
			lastTitle,
	))

	for _, each := range m.tokens.table[first:last] {
		line := m.tokenLine(each)
		if hasLast {
			line += m.colors.faint.Render(m.lastTransaction(each.ID))
		}

		lines = append(lines, line)
	}

	return panel{
		title: "Tokens", note: strconv.Itoa(len(m.tokens.table)),
		border: m.colors.accent, lines: lines,
	}
}

// tokenLine returns a token with its status.
func (m *Model) tokenLine(each tokenapi.Token) string {
	marker := "  "
	style := m.colors.plain

	if strings.EqualFold(each.ID, m.tokens.selected) {
		marker = m.colors.key.Render("▸ ")
		style = m.colors.strong
	}

	return marker + style.Render(fit(clean(each.ID), tokenIDWidth)) +
		paint(
			m.tokenColor(each.Status),
			fit(clean(each.Status), tokenStatusWidth),
		)
}

// tokenColor returns the color of a status of the token table.
func (m *Model) tokenColor(status string) color.Color {
	switch status {
	case token.StatusAccepted.String():
		return m.colors.available
	case token.StatusBlocked.String():
		return m.colors.faulted
	default:
		return m.colors.waiting
	}
}

// lastTransaction tells where and when an idTag last started one.
func (m *Model) lastTransaction(idTag string) string {
	for _, event := range slices.Backward(m.events()) {
		start := event.GetStartTransaction()
		if start != nil && strings.EqualFold(start.GetIdTag(), idTag) {
			return clean(event.GetStationId()) + "  " +
				ago(event.GetReceivedAt().AsTime(), m.moment())
		}
	}

	return ""
}

// refusedPanel returns the idTags that were refused.
func (m *Model) refusedPanel(width int) panel {
	refused := m.refusedTags()
	lines := make([]string, 0, len(refused)*3+1)

	for index, event := range refused {
		start := event.GetStartTransaction()
		hint := ""

		if index == 0 {
			hint = m.keyHint("a", "accept")
		}

		lines = append(
			lines,
			spread(
				m.colors.strong.Render(clean(start.GetIdTag()))+"  "+
					paint(
						m.colors.faulted,
						specName(start.GetIdTagInfo().GetStatus()),
					),
				hint, width-frameWidth,
			),
			m.colors.faint.Render(
				clean(event.GetStationId())+"  "+
					ago(event.GetReceivedAt().AsTime(), m.moment()),
			),
			"",
		)
	}

	if len(refused) == 0 {
		lines = append(lines, m.colors.faint.Render("None"))
	}

	return panel{
		title: "Refused idTags", note: "", border: m.colors.line,
		lines: lines,
	}
}

// drawTokenForm draws the open form over screen.
func (m *Model) drawTokenForm(screen string) string {
	opened := m.tokens.form
	title := opened.title

	if opened.token.ID != "" {
		title += " " + clean(opened.token.ID)
	}

	lines := append(
		strings.Split(
			strings.TrimRight(opened.form.View(), " \n"), "\n",
		),
		"", m.keyHint("tab", "next field")+"   "+m.keyHint("esc", "back"),
	)

	return m.drawOver(screen, panel{
		title: title, note: "", border: m.colors.accent, lines: lines,
	}, tokenFormWidth, len(lines)+frameHeight)
}
