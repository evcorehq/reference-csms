package tui

import (
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/fleet"
)

// The sizes of the Fleet screen, in cells.
const (
	overviewHeight = 7
	nowWidth       = 34
	cardMinWidth   = 32
	cardHeight     = 6
	// eventsMinHeight is what the station cards leave for the events.
	eventsMinHeight = 6
	// axisWidth is the width of the labels beside a graph.
	axisWidth = 5
	// eventNameWidth fits StatusNotification. The two longer names are rare,
	// so they push the text behind them.
	eventNameWidth = 20
	stationWidth   = 12
	// connectorIndent is where the status starts in a connector line.
	connectorIndent = 4
	percentWidth    = 6
	percent         = 100
)

// fleetPowerWindow is the time that the graph of the fleet power shows.
const fleetPowerWindow = 30 * time.Minute

// visibleStations returns the stations whose id contains the find text.
func (m *Model) visibleStations() []*fleet.Station {
	wanted := strings.ToLower(m.find.Value())

	return slices.DeleteFunc(
		slices.Clone(m.state().Stations()),
		func(station *fleet.Station) bool {
			return !strings.Contains(strings.ToLower(station.ID), wanted)
		},
	)
}

// selectedIndex returns the place of the selected station, or -1.
func (m *Model) selectedIndex(stations []*fleet.Station) int {
	return slices.IndexFunc(stations, func(station *fleet.Station) bool {
		return station.ID == m.selected
	})
}

// keepSelection selects the first visible station when the selected one is
// not visible.
func (m *Model) keepSelection() {
	stations := m.visibleStations()
	if len(stations) > 0 && m.selectedIndex(stations) < 0 {
		m.selected = stations[0].ID
	}
}

// moveSelection moves the selection between the cards.
func (m *Model) moveSelection(msg tea.KeyPressMsg) {
	var step int

	switch {
	case key.Matches(msg, m.keys.left):
		step = -1
	case key.Matches(msg, m.keys.right):
		step = 1
	case key.Matches(msg, m.keys.up):
		step = -m.cardColumns()
	case key.Matches(msg, m.keys.down):
		step = m.cardColumns()
	default:
		return
	}

	stations := m.visibleStations()

	next := m.selectedIndex(stations) + step
	if next >= 0 && next < len(stations) {
		m.selected = stations[next].ID
	}
}

// cardColumns returns the number of station cards beside each other.
func (m *Model) cardColumns() int {
	return max(1, m.width/cardMinWidth)
}

// drawFleet draws the overview, a card for each station and the newest
// events.
func (m *Model) drawFleet(width, height int) string {
	stations := m.visibleStations()
	overview := lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.nowPanel().render(&m.colors, nowWidth, overviewHeight),
		m.powerPanel(width-nowWidth),
	)

	if len(stations) == 0 {
		return overview + "\n" +
			m.emptyPanel().render(&m.colors, width, height-overviewHeight)
	}

	room := (height - overviewHeight - eventsMinHeight) / cardHeight
	columns := m.cardColumns()
	rows := min(room, (len(stations)+columns-1)/columns)
	eventsHeight := height - overviewHeight - rows*cardHeight

	return strings.Join([]string{
		overview,
		m.cards(stations, width, rows),
		m.eventsPanel(eventsHeight).render(&m.colors, width, eventsHeight),
	}, "\n")
}

// emptyPanel tells why there is no station to show.
func (m *Model) emptyPanel() panel {
	var lines []string

	switch {
	case m.link == linkLost:
		lines = []string{
			"",
			paintBold(m.colors.faulted, "✕ The engine does not answer."),
			"",
			m.linkError,
			"",
			m.colors.faint.Render(
				"The TUI tries again until the Events API opens.",
			),
		}
	case m.find.Value() != "":
		lines = []string{
			"", "No Charge Point id contains " + clean(m.find.Value()) + ".",
		}
	default:
		lines = []string{"", "Waiting for the first Charge Point."}
	}

	return panel{
		title: "Charge Points", note: "", border: m.colors.line, lines: lines,
	}
}

// totals are the numbers of a whole fleet.
type totals struct {
	stations, connected, charging, transactions, faulted int
	power                                                float64
}

// count returns the numbers of stations.
func count(stations []*fleet.Station) totals {
	var sum totals

	sum.stations = len(stations)

	for _, station := range stations {
		sum.power += station.Power()
		if station.Connected {
			sum.connected++
		}

		for _, connector := range station.Connectors() {
			sum.add(connector)
		}
	}

	return sum
}

// add counts one connector.
func (t *totals) add(connector *fleet.Connector) {
	if connector.Transaction != nil {
		t.transactions++
	}

	//nolint:exhaustive // the panel counts only these two
	switch connector.Status.GetStatus() {
	case types.ChargePointStatus_CHARGE_POINT_STATUS_CHARGING:
		t.charging++
	case types.ChargePointStatus_CHARGE_POINT_STATUS_FAULTED:
		t.faulted++
	default:
	}
}

// nowPanel returns the numbers of the whole fleet.
func (m *Model) nowPanel() panel {
	sum := count(m.state().Stations())

	line := func(name, value string, ink color.Color) string {
		return m.fact(name, paintBold(ink, value), nowWidth)
	}

	faultedInk := m.colors.text
	if sum.faulted > 0 {
		faultedInk = m.colors.faulted
	}

	return panel{
		title:  "Now",
		note:   "",
		border: m.colors.line,
		lines: []string{
			line(
				"Connected",
				strconv.Itoa(sum.connected)+" / "+
					strconv.Itoa(sum.stations),
				m.colors.text,
			),
			line("Charging", strconv.Itoa(sum.charging), m.colors.charging),
			line(
				"Open transactions",
				strconv.Itoa(sum.transactions),
				m.colors.text,
			),
			line("Faulted", strconv.Itoa(sum.faulted), faultedInk),
			line(
				"Power",
				kilowatts(m.motion.at(fleetPower, sum.power)),
				m.colors.text,
			),
		},
	}
}

// fact returns a line of a panel of the given width: a name and its value.
func (m *Model) fact(name, value string, panelWidth int) string {
	return spread(m.colors.faint.Render(name), value, panelWidth-frameWidth)
}

// powerPanel draws the power of the fleet over the last 30 minutes.
func (m *Model) powerPanel(width int) string {
	columns := width - frameWidth - axisWidth
	values := resample(
		m.state().Power(),
		m.moment().Add(-fleetPowerWindow), m.moment(),
		columns*dotColumns,
	)
	top := axisTop(values)
	rows := area(values, top, columns, overviewHeight-frameHeight)

	for index, row := range rows {
		label := ""

		switch index {
		case 0:
			label = number(top/kilo, axisDecimals(top/kilo))
		case len(rows) - 1:
			label = "0"
		default:
		}

		rows[index] = m.colors.faint.Render(
			spread("", label, axisWidth-1),
		) + " " + paint(m.colors.charging, row)
	}

	return panel{
		title: "Fleet power, last 30 min", note: "kW",
		border: m.colors.line, lines: rows,
	}.render(&m.colors, width, overviewHeight)
}

// cards draws the rows of station cards that hold the selected one.
func (m *Model) cards(stations []*fleet.Station, width, rows int) string {
	columns := m.cardColumns()
	selectedRow := max(0, m.selectedIndex(stations)) / columns
	first := max(0, selectedRow-rows+1) * columns
	drawn := make([]string, rows)

	for row := range drawn {
		start := min(len(stations), first+row*columns)
		end := min(len(stations), start+columns)
		drawn[row] = m.cardRow(stations[start:end], width)
	}

	return strings.Join(drawn, "\n")
}

// cardRow draws the cards beside each other. It leaves the place of a
// missing card empty.
func (m *Model) cardRow(stations []*fleet.Station, width int) string {
	columns := m.cardColumns()
	line := make([]string, columns)

	for column := range line {
		// The first cards take the cells that do not divide evenly.
		cardWidth := width / columns
		if column < width%columns {
			cardWidth++
		}

		line[column] = blank(cardWidth, cardHeight)
		if column < len(stations) {
			line[column] = m.card(stations[column], cardWidth)
		}
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, line...)
}

// card draws one station.
func (m *Model) card(station *fleet.Station, width int) string {
	drawn := panel{
		title:  clean(station.ID),
		note:   modelName(station, width),
		border: m.motion.flash(station.ID, m.colors.line),
		lines:  m.disconnectedLines(station),
	}

	if station.Connected {
		drawn.lines = m.connectorLines(station, width-frameWidth)
	}

	if station.Connected && hasFault(station) {
		drawn.border = m.colors.faulted
	}

	if station.ID != m.selected {
		return drawn.render(&m.colors, width, cardHeight)
	}

	if !station.Connected || !hasFault(station) {
		drawn.border = m.motion.flash(station.ID, m.colors.accent)
	}

	return highlight(
		drawn.render(&m.colors, width, cardHeight), m.colors.selected,
	)
}

// modelName returns the vendor and the model of a station, or only the model
// when the card has no room for both.
func modelName(station *fleet.Station, width int) string {
	// The borders, the lines and the spaces around the two texts.
	const around = 9

	model := clean(station.Boot.GetChargePointModel())
	full := strings.TrimSpace(
		clean(station.Boot.GetChargePointVendor()) + " " + model,
	)

	if lipgloss.Width(station.ID+full)+around > width {
		return model
	}

	return full
}

// hasFault tells if a connector, or the station itself, is Faulted.
func hasFault(station *fleet.Station) bool {
	return slices.ContainsFunc(
		station.Connectors(),
		func(connector *fleet.Connector) bool {
			return connector.Status.GetStatus() ==
				types.ChargePointStatus_CHARGE_POINT_STATUS_FAULTED
		},
	)
}

// disconnectedLines tells since when, and why, a station is away.
func (m *Model) disconnectedLines(station *fleet.Station) []string {
	lines := []string{"", paintBold(m.colors.off, "◌ Disconnected")}

	if station.Closed != nil {
		lines = append(lines, m.colors.faint.Render(
			"close code "+
				strconv.FormatUint(uint64(station.Closed.GetCode()), 10)+
				", "+ago(station.ConnectionAt, m.moment()),
		))
	}

	return lines
}

// connectorLines returns the connectors of a card. Each one has a second
// line with its state of charge while all of them fit.
func (m *Model) connectorLines(station *fleet.Station, width int) []string {
	const room = cardHeight - frameHeight

	connectors := cardConnectors(station)
	if len(connectors) == 0 {
		return []string{"", m.colors.faint.Render("No status yet")}
	}

	var short, long []string

	for _, connector := range connectors {
		line := m.connectorLine(connector, width)
		short = append(short, line)
		long = append(long, line)

		if charge, known := connector.StateOfCharge(); known {
			moving := m.motion.at(chargeOf(station, connector), charge)
			long = append(long, m.chargeLine(connector, moving, width))
		}
	}

	switch {
	case len(long) <= room:
		return long
	case len(short) <= room:
		return short
	default:
		hidden := len(short) - room + 1

		return append(
			short[:room-1],
			m.colors.faint.Render(strconv.Itoa(hidden)+" more connectors"),
		)
	}
}

// cardConnectors returns the connectors that a card shows. Connector 0 is
// the Charge Point itself (OCPP 1.6, section 6.47), so a card shows it only
// when it is not Available.
func cardConnectors(station *fleet.Station) []*fleet.Connector {
	return slices.DeleteFunc(
		slices.Clone(station.Connectors()),
		func(connector *fleet.Connector) bool {
			state := connector.Status.GetStatus()

			return connector.ID == 0 &&
				(state == types.
					ChargePointStatus_CHARGE_POINT_STATUS_UNSPECIFIED ||
					state == types.
						ChargePointStatus_CHARGE_POINT_STATUS_AVAILABLE)
		},
	)
}

// connectorLine returns the status of a connector and its power, or its
// error code.
func (m *Model) connectorLine(connector *fleet.Connector, width int) string {
	state := connector.Status.GetStatus()
	symbol, ink := m.colors.status(state)
	name := specName(state)

	if name == "" {
		name = "No status yet"
	}

	right := ""

	switch power, measured := connector.Power(); {
	case state == types.ChargePointStatus_CHARGE_POINT_STATUS_FAULTED:
		right = paint(ink, specName(connector.Status.GetErrorCode()))
	case measured && connector.Transaction != nil:
		right = m.colors.plain.Render(kilowatts(power))
	default:
	}

	return spread(
		m.colors.faint.Render(strconv.Itoa(int(connector.ID)))+" "+
			paintBold(ink, symbol+" "+name)+" ",
		right,
		width,
	)
}

// chargeLine returns the state of charge as a bar and a percentage.
func (m *Model) chargeLine(
	connector *fleet.Connector,
	charge float64,
	width int,
) string {
	_, ink := m.colors.status(connector.Status.GetStatus())
	filled, rest := gauge(
		charge/percent, max(0, width-connectorIndent-percentWidth),
	)

	return strings.Repeat(" ", connectorIndent) + paint(ink, filled) +
		paint(m.colors.line, rest) +
		m.colors.faint.Render(spread("", number(charge, 0)+"%", percentWidth))
}

// eventsPanel returns the newest events, one in each line.
func (m *Model) eventsPanel(height int) panel {
	lines := make([]string, 0, height)

	for _, event := range slices.Backward(m.events()) {
		if len(lines) == height-frameHeight {
			break
		}

		lines = append(lines, m.eventLine(
			event,
			m.colors.strong.Render(
				fit(clean(event.GetStationId()), stationWidth),
			)+"  ",
		))
	}

	return panel{
		title: "Events", note: "newest first",
		border: m.colors.line, lines: lines,
	}
}

// eventLine returns an event in one line. subject stands behind the time.
func (m *Model) eventLine(event *events.Event, subject string) string {
	told := m.colors.summarize(event)
	nameWidth := max(eventNameWidth, len(told.name))

	return m.colors.faint.Render(clock(event.GetReceivedAt().AsTime())) +
		"  " + subject +
		paint(told.ink, fit(told.name, nameWidth)) +
		"  " + m.colors.plain.Render(told.text())
}
