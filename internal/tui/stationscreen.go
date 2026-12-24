package tui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/fleet"
)

// The sizes of the Station screen, in cells.
const (
	factsMaxWidth = 42
	factsMinWidth = 32
	// factsMaxHeight fits every fact of a station and of a transaction.
	factsMaxHeight = 20
	// maxStatusRows is the number of connectors with a status history.
	maxStatusRows = 4
	// clockWidth is the width of a time of day without seconds.
	clockWidth = 5
	// clockSpace is the width that each time under a graph gets.
	clockSpace = 12
)

// idleWindow is the time that the graph shows without a transaction.
const idleWindow = time.Hour

// noConnector is no connectorId, so the Station screen picks one.
const noConnector = -1

// pressStation takes a key of the Station screen.
func (m *Model) pressStation(msg tea.KeyPressMsg) {
	switch {
	case key.Matches(msg, m.keys.back):
		m.screen = fleetScreen
	case key.Matches(msg, m.keys.open):
		m.screen = conversationScreen
	case key.Matches(msg, m.keys.left):
		m.turnStation(-1)
	case key.Matches(msg, m.keys.right):
		m.turnStation(1)
	case key.Matches(msg, m.keys.connector):
		m.nextConnector()
	case key.Matches(msg, m.keys.measurand):
		m.nextQuantity()
	default:
	}
}

// turnStation selects a station beside the selected one.
func (m *Model) turnStation(step int) {
	stations := m.visibleStations()

	next := m.selectedIndex(stations) + step
	if next >= 0 && next < len(stations) {
		m.selected = stations[next].ID
	}
}

// nextConnector shows the next connector of the selected station.
func (m *Model) nextConnector() {
	station, known := m.state().Station(m.selected)
	if !known {
		return
	}

	shown, found := m.shownConnector(station)
	if !found {
		return
	}

	connectors := station.Connectors()
	next := (slices.Index(connectors, shown) + 1) % len(connectors)
	m.connector = connectors[next].ID
}

// nextQuantity shows the next quantity of the shown connector.
func (m *Model) nextQuantity() {
	station, known := m.state().Station(m.selected)
	if !known {
		return
	}

	connector, found := m.shownConnector(station)
	if !found {
		return
	}

	shown, measured := m.shownQuantity(connector)
	if !measured {
		return
	}

	quantities := connector.Quantities()
	next := (slices.Index(quantities, shown) + 1) % len(quantities)
	m.quantity = quantities[next]
}

// shownConnector returns the connector that the user chose. Without a
// choice, it is the first one with a transaction, or the first one that is
// not connector 0.
func (m *Model) shownConnector(
	station *fleet.Station,
) (*fleet.Connector, bool) {
	chosen, known := station.Connector(m.connector)
	if known {
		return chosen, true
	}

	connectors := station.Connectors()
	if len(connectors) == 0 {
		return nil, false
	}

	busy := slices.IndexFunc(
		connectors,
		func(connector *fleet.Connector) bool {
			return connector.Transaction != nil
		},
	)
	if busy >= 0 {
		return connectors[busy], true
	}

	if connectors[0].ID == 0 && len(connectors) > 1 {
		return connectors[1], true
	}

	return connectors[0], true
}

// shownQuantity returns the quantity that the user chose. Without a choice,
// it is the active power, or else the first one.
func (m *Model) shownQuantity(
	connector *fleet.Connector,
) (fleet.Quantity, bool) {
	quantities := connector.Quantities()
	if len(quantities) == 0 {
		return anyQuantity(), false
	}

	if slices.Contains(quantities, m.quantity) {
		return m.quantity, true
	}

	power := slices.IndexFunc(quantities, func(each fleet.Quantity) bool {
		return each.Measurand ==
			types.Measurand_MEASURAND_POWER_ACTIVE_IMPORT
	})

	return quantities[max(0, power)], true
}

// drawStation draws one station: its facts, its transaction, a graph, the
// status history and its newest events.
func (m *Model) drawStation(
	station *fleet.Station,
	width, height int,
) string {
	factsWidth := min(factsMaxWidth, max(factsMinWidth, width*3/10))
	upper := min(factsMaxHeight, height-eventsMinHeight+1)
	statusRows := min(maxStatusRows, max(1, len(station.Connectors())))
	statusHeight := statusRows + 1 + frameHeight
	connector, _ := m.shownConnector(station)

	facts := lipgloss.JoinVertical(
		lipgloss.Left,
		m.stationPanel(station, factsWidth).
			render(&m.colors, factsWidth, upper/2),
		m.transactionPanel(connector, factsWidth).
			render(&m.colors, factsWidth, upper-upper/2),
	)
	graphs := lipgloss.JoinVertical(
		lipgloss.Left,
		m.quantityPanel(connector, width-factsWidth, upper-statusHeight),
		m.statusPanel(station, connector, width-factsWidth, statusRows),
	)

	return lipgloss.JoinHorizontal(lipgloss.Top, facts, graphs) + "\n" +
		m.stationEvents(station, height-upper).
			render(&m.colors, width, height-upper)
}

// stationPanel returns what the station told in its BootNotification (OCPP
// 1.6, section 6.3) and the engine's answer.
func (m *Model) stationPanel(station *fleet.Station, width int) panel {
	fact := func(name, value string) string {
		return m.fact(name, m.colors.plain.Render(clean(value)), width)
	}
	boot := station.Boot
	drawn := panel{
		title:  clean(station.ID),
		note:   "Connected",
		border: m.colors.accent,
		lines:  nil,
	}

	if !station.Connected {
		drawn.note = "Disconnected"
		drawn.border = m.colors.off
		drawn.lines = m.disconnectedLines(station)[1:]
	}

	if boot == nil {
		drawn.lines = append(
			drawn.lines, m.colors.faint.Render("No BootNotification yet"),
		)

		return drawn
	}

	registration := m.colors.available
	if boot.GetStatus() !=
		types.RegistrationStatus_REGISTRATION_STATUS_ACCEPTED {
		registration = m.colors.waiting
	}

	drawn.lines = append(
		drawn.lines,
		fact("Vendor", boot.GetChargePointVendor()),
		fact("Model", boot.GetChargePointModel()),
		m.fact(
			"Registration",
			paint(registration, specName(boot.GetStatus())), width,
		),
		fact("Booted", clock(station.BootedAt)),
		fact("Heartbeat interval", strconv.Itoa(int(boot.GetInterval()))+" s"),
		fact("Subprotocol", station.Subprotocol),
	)

	// The spec makes these two optional.
	if firmware := boot.GetFirmwareVersion(); firmware != "" {
		drawn.lines = append(drawn.lines, fact("Firmware", firmware))
	}

	if serial := boot.GetChargePointSerialNumber(); serial != "" {
		drawn.lines = append(drawn.lines, fact("Serial number", serial))
	}

	return drawn
}

// transactionPanel returns the open transaction of a connector.
func (m *Model) transactionPanel(
	connector *fleet.Connector,
	width int,
) panel {
	if connector == nil || connector.Transaction == nil {
		return panel{
			title: "Transaction", note: "", border: m.colors.line,
			lines: []string{m.colors.faint.Render("No open transaction")},
		}
	}

	fact := func(name, value string) string {
		return m.fact(name, m.colors.plain.Render(value), width)
	}
	start := connector.Transaction.Start
	startedAt := start.GetTimestamp().AsTime()
	lines := []string{
		fact("idTag", clean(start.GetIdTag())),
		fact("Started", clock(startedAt)),
		fact("Duration", lasted(m.moment().Sub(startedAt))),
	}

	energy, metered := connector.Energy()
	if metered {
		lines = append(lines, m.fact(
			"Energy", m.colors.strong.Render(number(energy/kilo, 1)+" kWh"),
			width,
		))
	}

	if charge, known := connector.StateOfCharge(); known {
		lines = append(lines, spread(
			m.colors.faint.Render("SoC "),
			m.chargeLine(connector, charge, width-frameWidth-connectorIndent),
			width-frameWidth,
		))
	}

	meterStart := float64(start.GetMeterStart())
	lines = append(lines, fact("Meter start", number(meterStart, 0)+" Wh"))

	if metered {
		lines = append(
			lines, fact("Meter now", number(meterStart+energy, 0)+" Wh"),
		)
	}

	return panel{
		title:  "Transaction " + strconv.Itoa(int(connector.Transaction.ID)),
		note:   connectorName(connector.ID),
		border: m.colors.line,
		lines:  lines,
	}
}

// quantityPanel draws the samples of the shown quantity since the start of
// the transaction, or over the last hour without one.
func (m *Model) quantityPanel(
	connector *fleet.Connector,
	width, height int,
) string {
	drawn := panel{
		title: "Meter values", note: "", border: m.colors.line,
		lines: []string{m.colors.faint.Render("No meter values yet")},
	}

	if connector == nil {
		return drawn.render(&m.colors, width, height)
	}

	quantity, measured := m.shownQuantity(connector)
	if !measured {
		return drawn.render(&m.colors, width, height)
	}

	from := m.moment().Add(-idleWindow)
	if connector.Transaction != nil {
		from = connector.Transaction.Start.GetTimestamp().AsTime()
	}

	scale, unit := displayUnit(quantity.Unit)
	drawn.title = "Connector " + strconv.Itoa(int(connector.ID)) + "  " +
		quantityName(quantity)
	drawn.note = unit

	drawn.lines = append(
		m.graph(
			graphData{
				samples:  connector.Samples(quantity),
				from:     from,
				until:    m.moment(),
				scale:    scale,
				register: isRegister(quantity.Measurand),
			},
			width-frameWidth, height-frameHeight-1,
		),
		m.lastValues(connector, quantity),
	)

	return drawn.render(&m.colors, width, height)
}

// graphData is what a graph shows.
type graphData struct {
	samples     []fleet.Sample
	from, until time.Time
	// scale divides the values for the labels.
	scale float64
	// register tells that the values only grow, such as a meter reading,
	// so the axis starts at the lowest one and not at 0.
	register bool
}

// axis returns the value at the bottom of the graph, and how far its top is
// above that.
//
//nolint:revive // the comment names the two results
func (d graphData) axis() (float64, float64) {
	var base float64

	values := make([]float64, 0, len(d.samples))

	for _, sample := range d.samples {
		if !sample.At.Before(d.from) {
			values = append(values, sample.Value)
		}
	}

	if d.register {
		base = lowest(values)
		for index := range values {
			values[index] -= base
		}
	}

	return base, axisTop(values)
}

// graph draws data with its two axes, in width by height cells.
func (m *Model) graph(data graphData, width, height int) []string {
	base, top := data.axis()
	decimals := axisDecimals(top / data.scale)
	highLabel := number((base+top)/data.scale, decimals)
	lowLabel := number(base/data.scale, decimals)
	labelWidth := max(len(highLabel), len(lowLabel))
	columns := width - labelWidth - 1

	values := resample(
		data.samples, data.from, data.until, columns*dotColumns,
	)
	for index := range values {
		values[index] -= base
	}

	rows := area(values, top, columns, height-1)
	for index, row := range rows {
		label := ""

		switch index {
		case 0:
			label = highLabel
		case len(rows) - 1:
			label = lowLabel
		default:
		}

		rows[index] = m.colors.faint.Render(
			spread("", label, labelWidth),
		) + " " + paint(m.colors.charging, row)
	}

	return append(
		rows,
		strings.Repeat(" ", labelWidth+1)+
			m.colors.faint.Render(timeAxis(data.from, data.until, columns)),
	)
}

// timeAxis returns times of day at equal distances over width cells: the
// first one is from and the last one is until.
func timeAxis(from, until time.Time, width int) string {
	gaps := max(1, width/clockSpace-1)

	var line strings.Builder

	for index := range gaps + 1 {
		start := (width - clockWidth) * index / gaps
		moment := from.Add(until.Sub(from) * time.Duration(index) /
			time.Duration(gaps))
		_, _ = line.WriteString(
			strings.Repeat(" ", max(0, start-line.Len())) +
				clock(moment)[:clockWidth],
		)
	}

	return line.String()
}

// lastValues returns the last value of each quantity, the shown one first.
func (m *Model) lastValues(
	connector *fleet.Connector,
	shown fleet.Quantity,
) string {
	texts := []string{m.lastValue(connector, shown, m.colors.strong)}

	for _, quantity := range connector.Quantities() {
		if quantity != shown {
			texts = append(
				texts, m.lastValue(connector, quantity, m.colors.plain),
			)
		}
	}

	return strings.Join(texts, "   ")
}

// lastValue returns the last value of a quantity with its unit and phase.
func (m *Model) lastValue(
	connector *fleet.Connector,
	quantity fleet.Quantity,
	style lipgloss.Style,
) string {
	samples := connector.Samples(quantity)
	scale, unit := displayUnit(quantity.Unit)
	text := style.Render(
		number(samples[len(samples)-1].Value/scale, 1) + " " + unit,
	)

	if phase := specName(quantity.Phase); phase != "" {
		text += m.colors.faint.Render(" " + phase)
	}

	return text
}

// statusWindow returns the time that the status history shows: the shortest
// one that holds every change, up to 4 hours.
func statusWindow(connectors []*fleet.Connector, now time.Time) time.Duration {
	const longest = 4 * time.Hour

	for window := longest / 8; window < longest; window += window {
		older := func(connector *fleet.Connector) bool {
			return len(connector.History) > 0 &&
				connector.History[0].At.Before(now.Add(-window))
		}
		if !slices.ContainsFunc(connectors, older) {
			return window
		}
	}

	return longest
}

// windowName returns "30 min" or "4 h".
func windowName(window time.Duration) string {
	if window < time.Hour {
		return strconv.Itoa(int(window/time.Minute)) + " min"
	}

	return strconv.Itoa(int(window/time.Hour)) + " h"
}

// statusPanel draws the status history of the connectors.
func (m *Model) statusPanel(
	station *fleet.Station,
	shown *fleet.Connector,
	width, rows int,
) string {
	const labelWidth = 2

	connectors := station.Connectors()
	window := statusWindow(connectors, m.moment())
	first := max(0, slices.Index(connectors, shown)-rows+1)
	columns := width - frameWidth - labelWidth
	lines := make([]string, 0, rows+1)

	last := min(len(connectors), first+rows)

	for _, connector := range connectors[first:last] {
		label := m.colors.faint
		if connector == shown {
			label = m.colors.key
		}

		lines = append(
			lines,
			label.Render(fit(strconv.Itoa(int(connector.ID)), labelWidth))+
				m.statusBar(connector.History, window, columns),
		)
	}

	lines = append(lines, strings.Repeat(" ", labelWidth)+
		m.colors.faint.Render(
			timeAxis(m.moment().Add(-window), m.moment(), columns),
		))

	return panel{
		title: "Connector status, last " + windowName(window), note: "",
		border: m.colors.line, lines: lines,
	}.render(&m.colors, width, rows+1+frameHeight)
}

// statusBar draws a status history as blocks of color. Each block starts
// with the symbol of its status, and with its name when it is wide enough.
func (m *Model) statusBar(
	history []fleet.StatusChange,
	window time.Duration,
	width int,
) string {
	var line strings.Builder

	from := m.moment().Add(-window)
	column := func(moment time.Time) int {
		share := float64(moment.Sub(from)) / float64(window)

		return min(width, max(0, int(share*float64(width))))
	}

	for index, change := range history {
		start, end := column(change.At), width
		if index+1 < len(history) {
			end = column(history[index+1].At)
		}

		if index == 0 {
			_, _ = line.WriteString(strings.Repeat(" ", start))
		}

		symbol, ink := m.colors.status(change.Status)
		text := symbol + " " + specName(change.Status)

		if lipgloss.Width(text) > end-start {
			text = symbol
		}

		_, _ = line.WriteString(
			m.colors.active.Background(ink).Render(fit(text, end-start)),
		)
	}

	return line.String()
}

// stationEvents returns the newest events of one station.
func (m *Model) stationEvents(station *fleet.Station, height int) panel {
	lines := make([]string, 0, height)

	for _, event := range slices.Backward(m.events()) {
		if len(lines) == height-frameHeight {
			break
		}

		if event.GetStationId() == station.ID {
			lines = append(lines, m.eventLine(event, ""))
		}
	}

	return panel{
		title: "Events of " + clean(station.ID), note: "newest first",
		border: m.colors.line, lines: lines,
	}
}
