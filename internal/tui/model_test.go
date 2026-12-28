//go:build !functional && !integration

package tui

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// testNow is the time on the clock of the tests. It is a local time, because
// the screens show the local time.
func testNow() time.Time {
	//nolint:gosmopolitan // the screens show the local time
	return time.Date(2026, time.December, 24, 22, 59, 47, 0, time.Local)
}

// styling matches the sequences that set colors.
var styling = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// newTestModel returns a model with a screen of width by height cells.
func newTestModel(width, height int) *Model {
	model := NewModel(
		NewStream(nil), NewOperator("localhost:8081"),
		"localhost:8080", testNow(),
	)
	model.Update(tea.WindowSizeMsg{Width: width, Height: height})

	return model
}

// screen returns the text of the model without colors. It fails when a line
// or the screen does not have the size of the terminal.
func screen(t *testing.T, model *Model) string {
	t.Helper()

	content := model.View().Content
	lines := strings.Split(content, "\n")

	if len(lines) != model.height {
		t.Errorf("screen has %d lines, want %d", len(lines), model.height)
	}

	for index, line := range lines {
		if width := lipgloss.Width(line); width != model.width {
			t.Errorf(
				"line %d is %d cells wide, want %d", index, width, model.width,
			)
		}
	}

	return styling.ReplaceAllString(content, "")
}

// wantTexts fails for each text that the screen does not show.
func wantTexts(t *testing.T, model *Model, texts ...string) {
	t.Helper()

	shown := screen(t, model)
	for _, text := range texts {
		if !strings.Contains(shown, text) {
			t.Errorf("screen does not show %q:\n%s", text, shown)
		}
	}
}

// press sends keys to the model: a name such as "enter", or one letter.
func press(model *Model, keys ...string) {
	special := map[string]rune{
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft,
		"right": tea.KeyRight, "enter": tea.KeyEnter, "esc": tea.KeyEscape,
		"tab": tea.KeyTab, "end": tea.KeyEnd, "space": tea.KeySpace,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
	}

	for _, name := range keys {
		if code, found := special[name]; found {
			model.Update(tea.KeyPressMsg{Code: code})

			continue
		}

		model.Update(tea.KeyPressMsg{Code: []rune(name)[0], Text: name})
	}
}

// send gives the model events from a station, one second apart.
func send(model *Model, stationID string, batch ...*events.Event) {
	received := len(model.log.Events())

	for index, event := range batch {
		number := received + index
		event.StationId = stationID
		event.EventId = strconv.Itoa(number + 1)
		event.ReceivedAt = timestamppb.New(
			testNow().Add(time.Duration(number-60) * time.Second),
		)
	}

	model.Update(eventsMsg(batch))
}

func connected() *events.Event {
	return &events.Event{Body: &events.Event_Connected{
		Connected: &events.Connected{Subprotocol: "ocpp1.6"},
	}}
}

func disconnected(code uint32, reason string) *events.Event {
	return &events.Event{Body: &events.Event_Disconnected{
		Disconnected: &events.Disconnected{Code: code, Reason: reason},
	}}
}

func booted() *events.Event {
	return &events.Event{Body: &events.Event_BootNotification{
		BootNotification: &events.BootNotification{
			ChargePointVendor: "Evcore",
			ChargePointModel:  "AC-22",
			Status: types.
				RegistrationStatus_REGISTRATION_STATUS_ACCEPTED,
		},
	}}
}

func reported(
	connectorID int32,
	state types.ChargePointStatus,
	errorCode types.ChargePointErrorCode,
) *events.Event {
	return &events.Event{Body: &events.Event_StatusNotification{
		StatusNotification: &events.StatusNotification{
			ConnectorId: connectorID, Status: state, ErrorCode: errorCode,
		},
	}}
}

func started(connectorID, transactionID int32, idTag string) *events.Event {
	return &events.Event{Body: &events.Event_StartTransaction{
		StartTransaction: &events.StartTransaction{
			ConnectorId: connectorID, TransactionId: transactionID,
			IdTag: idTag, MeterStart: 120400,
			IdTagInfo: &types.IdTagInfo{Status: types.
				AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED},
		},
	}}
}

// metered returns MeterValues with a power in kW and a state of charge.
func metered(
	connectorID, transactionID int32,
	power, soc string,
) *events.Event {
	return &events.Event{Body: &events.Event_MeterValues{
		MeterValues: &events.MeterValues{
			ConnectorId: connectorID, TransactionId: &transactionID,
			MeterValue: []*types.MeterValue{{
				Timestamp: timestamppb.New(testNow().Add(-time.Minute)),
				SampledValue: []*types.SampledValue{
					{
						Value: power,
						Measurand: types.
							Measurand_MEASURAND_POWER_ACTIVE_IMPORT,
						Unit: types.UnitOfMeasure_UNIT_OF_MEASURE_KW,
					},
					{
						Value:     soc,
						Measurand: types.Measurand_MEASURAND_SOC,
						Unit:      types.UnitOfMeasure_UNIT_OF_MEASURE_PERCENT,
					},
				},
			}},
		},
	}}
}

// Statuses and error codes with shorter names.
const (
	available   = types.ChargePointStatus_CHARGE_POINT_STATUS_AVAILABLE
	charging    = types.ChargePointStatus_CHARGE_POINT_STATUS_CHARGING
	faulted     = types.ChargePointStatus_CHARGE_POINT_STATUS_FAULTED
	noError     = types.ChargePointErrorCode_CHARGE_POINT_ERROR_CODE_NO_ERROR
	groundFault = types.
			ChargePointErrorCode_CHARGE_POINT_ERROR_CODE_GROUND_FAILURE
)

// sendFleet gives the model three stations: one that charges, one with a
// fault and one that went away.
func sendFleet(model *Model) {
	send(
		model, "CP001",
		connected(), booted(),
		reported(0, available, noError),
		reported(1, charging, noError), started(1, 4182, "CARD-7"),
		metered(1, 4182, "11.04", "64"),
		reported(2, available, noError),
	)
	send(model, "CP002", connected(), reported(1, faulted, groundFault))
	send(model, "CP003", connected(), disconnected(1006, ""))
}

func TestFleetScreen(t *testing.T) {
	t.Parallel()

	model := newTestModel(138, 40)
	model.Update(linkMsg{problem: nil})
	sendFleet(model)

	wantTexts(
		t, model,
		"engine localhost:8080", "live",
		"2 / 3", "11.0 kW", "Fleet power, last 30 min",
		"CP001", "Evcore AC-22", "1 ▶ Charging", "64%", "2 ○ Available",
		"✕ Faulted", "GroundFailure",
		"◌ Disconnected", "close code 1006, ",
		"StartTransaction", "idTag CARD-7   transaction 4182   Accepted",
		"MeterValues", "11.04 kW   SoC 64%",
	)

	if strings.Contains(screen(t, model), "0 ○") {
		t.Error("the card shows connector 0, which is Available")
	}
}

func TestFleetScreenSizes(t *testing.T) {
	t.Parallel()

	for width := minWidth; width < 200; width += 23 {
		for height := minHeight; height < 60; height += 7 {
			model := newTestModel(width, height)
			screen(t, model)
			sendFleet(model)
			screen(t, model)
			press(model, "enter")
			screen(t, model)
			press(model, "enter")
			screen(t, model)
		}
	}
}

func TestSmallTerminal(t *testing.T) {
	t.Parallel()

	wantTexts(t, newTestModel(60, 10), "80 by 24")

	if content := newTestModel(0, 0).View().Content; content != "" {
		t.Errorf("screen with no size = %q", content)
	}
}

func TestLinkStates(t *testing.T) {
	t.Parallel()

	model := newTestModel(minWidth, minHeight)
	wantTexts(t, model, "connecting", "Waiting for the first Charge Point.")

	model.Update(linkMsg{
		problem: status.New(codes.Unavailable, "connection \x1b[31mrefused"),
	})
	wantTexts(
		t, model,
		"retrying", "The engine does not answer.",
		"connection \uFFFD[31mrefused",
	)

	model.Update(linkMsg{problem: nil})
	wantTexts(t, model, "live")
}

func TestSelection(t *testing.T) {
	t.Parallel()

	model := newTestModel(minWidth, minHeight)
	for number := range 7 {
		send(model, "CP00"+strconv.Itoa(number+1), connected())
	}

	steps := []struct{ key, want string }{
		{"left", "CP001"},
		{"up", "CP001"},
		{"right", "CP002"},
		{"j", "CP004"},
		{"j", "CP006"},
		{"down", "CP006"},
		{"l", "CP007"},
		{"x", "CP007"},
	}

	for _, step := range steps {
		press(model, step.key)

		if model.selected != step.want {
			t.Errorf(
				"after %s: selected %s, want %s",
				step.key, model.selected, step.want,
			)
		}

		// The cards scroll, so the selected one is always there.
		wantTexts(t, model, "─ "+step.want+" ─")
	}
}

func TestFind(t *testing.T) {
	t.Parallel()

	model := newTestModel(138, 40)
	sendFleet(model)
	press(model, "/", "p", "0", "0", "2", "enter")

	if model.selected != "CP002" {
		t.Errorf("selected %s, want CP002", model.selected)
	}

	wantTexts(t, model, "only p002", "show all")

	if strings.Contains(screen(t, model), "─ CP001 ─") {
		t.Error("the screen shows a station that does not match")
	}

	press(model, "/", "x")
	wantTexts(t, model, "No Charge Point id contains p002x.", "enter keep")
	press(model, "esc")
	wantTexts(t, model, "─ CP001 ─")
	press(model, "/", "3", "enter", "esc")
	wantTexts(t, model, "─ CP001 ─")
}

func TestQuit(t *testing.T) {
	t.Parallel()

	model := newTestModel(minWidth, minHeight)
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}

	_, quit := model.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	wantQuit(t, quit)

	press(model, "/")

	_, typed := model.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if typed != nil {
		if _, quits := typed().(tea.QuitMsg); quits {
			t.Error("q quits while the find field has the focus")
		}
	}

	_, quit = model.Update(ctrlC)
	wantQuit(t, quit)
}

// wantQuit fails when cmd does not end the program.
func wantQuit(t *testing.T, cmd tea.Cmd) {
	t.Helper()

	if cmd == nil {
		t.Fatal("the key does not quit")
	}

	if _, quits := cmd().(tea.QuitMsg); !quits {
		t.Error("the key does not quit")
	}
}

func TestClockAndTheme(t *testing.T) {
	t.Parallel()

	model := newTestModel(minWidth, minHeight)
	later := testNow().Add(time.Second)
	model.Update(tickMsg(later))
	wantTexts(t, model, clock(later))

	dark := model.View().Content
	model.Update(tea.BackgroundColorMsg{Color: lipgloss.Color("#ffffff")})

	if model.View().Content == dark {
		t.Error("a light terminal gets the colors of a dark one")
	}
}

func TestManyConnectors(t *testing.T) {
	t.Parallel()

	model := newTestModel(minWidth, minHeight)
	send(model, "CP001", connected())
	wantTexts(t, model, "No status yet")

	for connector := range int32(6) {
		send(model, "CP001", reported(connector+1, charging, noError))
	}

	wantTexts(t, model, "3 ▶ Charging", "3 more connectors")
}
