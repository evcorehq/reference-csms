//go:build !functional && !integration

package tui

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
)

// openConversation returns a model that shows the conversation of a station
// which sent meters MeterValues in its transaction.
func openConversation(width, height, meters int) *Model {
	model := newTestModel(width, height)
	send(
		model, "CP001",
		connected(), booted(), reported(1, charging, noError),
		started(1, 4182, "CARD-7"),
	)

	for count := range meters {
		send(model, "CP001", metered(1, 4182, "11.0", strconv.Itoa(count)))
	}

	press(model, "3")

	return model
}

func TestConversationScreen(t *testing.T) {
	t.Parallel()

	model := openConversation(138, 40, 2)
	press(model, "up", "up")
	wantTexts(
		t, model,
		"Charge Point", "Central System", "4 of 6",
		"─ Connected ─", "─ BootNotification ─", "◀╌", "╌ Accepted ╌",
		"StartTransaction ─", "▶│", "transaction 4182  Accepted",
		"OCPP 1.6 section 6.45", "StartTransaction.req",
		"meterStart", "120400", "reservationId    not sent",
		"StartTransaction.conf", "idTagInfo", "  status",
		"What the spec says", "section 4.8",
		"The Charge Point SHALL send a StartTransaction.req",
		"Read the section",
	)

	if link := specOf("StartTransaction").url(); !strings.Contains(
		model.View().Content, link,
	) {
		t.Errorf("the screen has no link to %s", link)
	}
}

func TestConversationFolds(t *testing.T) {
	t.Parallel()

	model := openConversation(138, 60, 9)
	wantTexts(t, model, "⋮ 7 more MeterValues", "7 of 7")

	press(model, "up", "enter")
	wantTexts(t, model, "6 of 13", "SoC 1%", "SoC 5%")

	press(model, "enter")
	wantTexts(t, model, "⋮ 7 more MeterValues", "6 of 7")

	// Other messages do not fold.
	press(model, "up", "up", "enter")
	wantTexts(t, model, "4 of 7")
}

// TestConversationFollows checks that the newest message stays selected
// until the user picks another one.
func TestConversationFollows(t *testing.T) {
	t.Parallel()

	model := openConversation(minWidth, minHeight, 0)
	wantTexts(t, model, "4 of 4")
	send(model, "CP001", reported(2, available, noError))
	wantTexts(t, model, "5 of 5")

	press(model, "up", "up", "up", "up", "up")
	send(model, "CP001", reported(2, faulted, groundFault))
	wantTexts(t, model, "1 of 6", "Connected")

	press(model, "end")
	wantTexts(t, model, "6 of 6", "GroundFailure")
	press(model, "up", "down", "down")
	send(model, "CP001", reported(2, available, noError))
	wantTexts(t, model, "7 of 7")
}

func TestConversationKeys(t *testing.T) {
	t.Parallel()

	model := openConversation(minWidth, minHeight, 1)
	send(model, "CP002", connected(), disconnected(1006, ""))

	press(model, "pgdown", "pgdown", "pgdown", "x")

	if shown := screen(t, model); strings.Contains(shown, "MeterValues.req") {
		t.Error("the message did not scroll")
	}

	press(model, "pgup", "pgup", "pgup", "pgup", "pgup", "pgup", "pgup")
	wantTexts(t, model, "MeterValues.req")

	press(model, "right")
	wantTexts(t, model, "─ CP002 ─", "Disconnected", "1006")
	press(model, "left", "esc")
	wantTexts(t, model, "Events of CP001")
	press(model, "enter")
	wantTexts(t, model, "Central System")

	empty := newTestModel(minWidth, minHeight)
	press(empty, "3", "enter", "up")
	wantTexts(t, empty, "Waiting for the first Charge Point.")
}

// TestSpecOf checks that each message of the Events API has a section and a
// quote. The two events of the connection and CallRefused are no messages.
func TestSpecOf(t *testing.T) {
	t.Parallel()

	fields := new(events.Event).ProtoReflect().Descriptor().
		Oneofs().Get(0).Fields()

	for index := range fields.Len() {
		name := string(fields.Get(index).Message().Name())
		isMessage := !strings.HasSuffix(name, "onnected") &&
			name != callRefused

		if (specOf(name).request != "") != isMessage ||
			(quoteOf(name) != "") != isMessage {
			t.Errorf("%s: %+v %q", name, specOf(name), quoteOf(name))
		}
	}

	want := "https://aasanchez.github.io/ocpp.md/ocpp16.html" +
		"#410-stop-transaction"
	if got := specOf("StopTransaction").url(); got != want {
		t.Errorf("url = %s, want %s", got, want)
	}

	want = "https://aasanchez.github.io/ocpp.md/ocpp16.html" +
		"#a04---security-event-notification"
	if got := specOf(securityEvent).url(); got != want {
		t.Errorf("url = %s, want %s", got, want)
	}
}

func TestSectionName(t *testing.T) {
	t.Parallel()

	for section, want := range map[string]string{
		"5.11": "OCPP 1.6 section 5.11",
		"M04":  "Security Whitepaper M04",
	} {
		if got := sectionName(section); got != want {
			t.Errorf("sectionName(%s) = %q, want %q", section, got, want)
		}
	}
}

func TestSplitFields(t *testing.T) {
	t.Parallel()

	request, answer := splitFields("DataTransfer", messageFields(
		(&events.DataTransfer{VendorId: "com.example"}).ProtoReflect(), 0,
	))

	if len(request) != 3 || request[0].name != "vendorId" {
		t.Errorf("request = %v", request)
	}

	if len(answer) != 2 || answer[1].name != "data" {
		t.Errorf("answer = %v", answer)
	}
}

func TestStrongKeywords(t *testing.T) {
	t.Parallel()

	got := withStrongKeywords("It SHALL NOT wait. It MAY send SHALLOW data.")
	want := "It **SHALL NOT** wait. It **MAY** send SHALLOW data."

	if got != want {
		t.Errorf("withStrongKeywords = %q, want %q", got, want)
	}
}

func TestMessageFields(t *testing.T) {
	t.Parallel()

	phase := metered(1, 7, "3.7", "50")
	sampled := phase.GetMeterValues().GetMeterValue()[0].GetSampledValue()
	sampled[0].Phase = types.Phase_PHASE_L1
	sampled[0].Location = types.Location_LOCATION_OUTLET

	// The message has its time in UTC in every time zone of the user.
	sent := testNow().Add(-time.Minute).UTC().Format(time.RFC3339)

	got := messageFields(phase.GetMeterValues().ProtoReflect(), 0)
	want := []field{
		{0, "connectorId", "1", false},
		{0, "transactionId", "7", false},
		{0, "meterValue", "", false},
		{1, "timestamp", sent, false},
		{
			1, "sampledValue", "3.7 kW Power.Active.Import L1 Outlet", false,
		},
		{1, "sampledValue", "50 % SoC", false},
	}

	if !slices.Equal(got, want) {
		t.Errorf("fields = %v, want %v", got, want)
	}

	unknown := &events.StatusNotification{Status: 99, ConnectorId: 0}

	got = messageFields(unknown.ProtoReflect(), 0)
	if !slices.Contains(got, field{0, "status", "99", false}) ||
		!slices.Contains(got, field{0, "connectorId", "0", false}) ||
		!slices.Contains(got, field{0, "timestamp", "not sent", true}) {
		t.Errorf("fields of an unknown status = %v", got)
	}
}
