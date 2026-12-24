//go:build !functional && !integration

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/fleet"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// openStation returns a model that shows CP001, with a transaction that
// started 45 minutes ago.
func openStation() *Model {
	model := newTestModel(138, 40)
	start := started(1, 4182, "CARD-7")
	start.GetStartTransaction().Timestamp = timestamppb.New(
		testNow().Add(-45 * time.Minute),
	)
	send(
		model, "CP001",
		connected(), booted(),
		reported(1, available, noError), reported(2, available, noError),
		reported(1, charging, noError), start,
		register("120400"), register("128300"),
		metered(1, 4182, "11.04", "64"),
	)
	press(model, "enter")

	return model
}

// register returns MeterValues with a meter reading in Wh.
func register(reading string) *events.Event {
	event := metered(1, 4182, reading, "64")
	sampled := event.GetMeterValues().GetMeterValue()[0].GetSampledValue()[0]
	sampled.Measurand = types.
		Measurand_MEASURAND_ENERGY_ACTIVE_IMPORT_REGISTER
	sampled.Unit = types.UnitOfMeasure_UNIT_OF_MEASURE_WH

	return event
}

func TestStationScreen(t *testing.T) {
	t.Parallel()

	model := openStation()
	firmware := "1.8.2"
	boot := booted()
	boot.GetBootNotification().FirmwareVersion = &firmware
	boot.GetBootNotification().ChargePointSerialNumber = &firmware
	send(model, "CP001", boot)

	wantTexts(
		t, model,
		"─ CP001 ─", "Connected ─", "Evcore", "Accepted", "ocpp1.6",
		"Firmware", "Serial number",
		"Transaction 4182", "CARD-7", "45:00", "7.9 kWh", "64%",
		"120400 Wh", "128300 Wh",
		"Connector 1  Power.Active.Import", "11.0 kW", "128.3 kWh",
		"Connector status, last 30 min", "▶", "Events of CP001",
	)
}

func TestStationScreenKeys(t *testing.T) {
	t.Parallel()

	model := openStation()
	send(model, "CP002", connected())

	press(model, "m")
	wantTexts(t, model, "Connector 1  SoC")
	press(model, "m")
	wantTexts(
		t, model, "Connector 1  Energy.Active.Import.Register", "128.3 kWh",
	)
	press(model, "tab")
	wantTexts(t, model, "No open transaction", "No meter values yet")
	press(model, "m", "tab")
	wantTexts(t, model, "Transaction 4182")

	press(model, "right", "tab", "m", "x")
	wantTexts(
		t, model, "─ CP002 ─", "No BootNotification yet",
		"No meter values yet", "Events of CP002",
	)
	press(model, "right", "left", "left")
	wantTexts(t, model, "─ CP001 ─")

	press(model, "esc")
	wantTexts(t, model, "Fleet power")
	press(model, "2")
	wantTexts(t, model, "Events of CP001")
	press(model, "1")
	wantTexts(t, model, "Fleet power")
}

func TestStationScreenEmpty(t *testing.T) {
	t.Parallel()

	model := newTestModel(minWidth, minHeight)
	press(model, "2", "tab", "m")
	wantTexts(t, model, "Waiting for the first Charge Point.")
}

func TestStationAway(t *testing.T) {
	t.Parallel()

	model := openStation()
	pending := booted()
	pending.GetBootNotification().Status = types.
		RegistrationStatus_REGISTRATION_STATUS_PENDING
	send(model, "CP001", pending, disconnected(1006, ""))
	wantTexts(
		t, model, "Disconnected ─", "close code 1006", "Pending",
	)
}

// TestConnectorZero checks that the screen starts with a real connector:
// connector 0 is the main controller.
func TestConnectorZero(t *testing.T) {
	t.Parallel()

	model := newTestModel(138, 40)
	send(model, "CP001", connected(), reported(0, available, noError))
	station, _ := model.log.Now().Station("CP001")

	for count, want := range []int32{0, 1} {
		if count > 0 {
			send(model, "CP001", reported(1, available, noError))
			station, _ = model.log.Now().Station("CP001")
		}

		if shown, _ := model.shownConnector(station); shown.ID != want {
			t.Errorf("shown connector %d, want %d", shown.ID, want)
		}
	}
}

func TestStatusWindow(t *testing.T) {
	t.Parallel()

	tests := map[time.Duration]string{
		0:                "30 min",
		45 * time.Minute: "1 h",
		3 * time.Hour:    "4 h",
		9 * time.Hour:    "4 h",
	}

	for age, want := range tests {
		connector := &fleet.Connector{History: []fleet.StatusChange{
			{At: testNow().Add(-age), Status: available},
		}}

		got := windowName(
			statusWindow([]*fleet.Connector{connector}, testNow()),
		)
		if got != want {
			t.Errorf("window for a change %v ago = %s, want %s", age, got, want)
		}
	}
}

func TestStatusBar(t *testing.T) {
	t.Parallel()

	model := newTestModel(138, 40)
	bar := styling.ReplaceAllString(model.statusBar([]fleet.StatusChange{
		{At: testNow().Add(-45 * time.Minute), Status: available},
		{At: testNow().Add(-15 * time.Minute), Status: faulted},
		{At: testNow().Add(-14 * time.Minute), Status: charging},
	}, time.Hour, 60), "")

	want := strings.Repeat(" ", 15) + fit("○ Available", 30) + "✕" +
		fit("▶ Charging", 14)
	if bar != want {
		t.Errorf("status bar = %q, want %q", bar, want)
	}
}

func TestTimeAxis(t *testing.T) {
	t.Parallel()

	//nolint:gosmopolitan // the axis has the local time
	from := time.Date(2026, time.December, 24, 19, 0, 0, 0, time.Local)

	got := timeAxis(from, from.Add(2*time.Hour), 36)
	if want := "19:00          20:00           21:00"; got != want {
		t.Errorf("timeAxis = %q, want %q", got, want)
	}
}

func TestLasted(t *testing.T) {
	t.Parallel()

	tests := map[time.Duration]string{
		-time.Second:                        "00:00",
		45 * time.Minute:                    "45:00",
		time.Hour + 123*time.Second:         "1:02:03",
		25*time.Hour + 500*time.Millisecond: "25:00:00",
	}

	for duration, want := range tests {
		if got := lasted(duration); got != want {
			t.Errorf("lasted(%v) = %q, want %q", duration, got, want)
		}
	}
}

func TestQuantityName(t *testing.T) {
	t.Parallel()

	quantity := fleet.Quantity{
		Measurand: types.Measurand_MEASURAND_VOLTAGE,
		Phase:     types.Phase_PHASE_L1_N,
		Location:  types.Location_LOCATION_INLET,
	}
	if got := quantityName(quantity); got != "Voltage L1-N Inlet" {
		t.Errorf("quantityName = %q", got)
	}

	quantity.Location = types.Location_LOCATION_OUTLET
	if got := quantityName(quantity); got != "Voltage L1-N" {
		t.Errorf("quantityName at the outlet = %q", got)
	}

	if got := lowest(nil); got != 0 {
		t.Errorf("lowest of nothing = %v, want 0", got)
	}
}

// TestKnownValues checks that a form starts with the shown connector and
// its transaction.
func TestKnownValues(t *testing.T) {
	t.Parallel()

	model := openStation()
	press(model, ":", "u", "n", "l", "enter")
	wantTexts(
		t, model, "Command to CP001", "▸ UnlockConnector",
		`"connectorId": 1`,
	)

	press(model, "esc", "esc", ":", "s", "t", "o", "p", "enter")
	wantTexts(t, model, `"transactionId": 4182`)

	small := newTestModel(minWidth, minHeight)
	press(small, ":")
	wantTexts(t, small, "Waiting for the first Charge Point.")
	send(small, "CP001", connected())
	press(small, ":", "a", "v", "a", "enter")
	wantTexts(t, small, "ChangeAvailability", `"type": "Inoperative"`)
}
