//go:build !functional && !integration

package tui

import (
	"testing"

	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
)

// told is an event and the summary it needs.
type told struct {
	event      *events.Event
	name, text string
}

// wantSummaries fails for each event with another summary.
func wantSummaries(t *testing.T, tests []told) {
	t.Helper()

	colors := newTheme(true)

	for _, test := range tests {
		got := colors.summarize(test.event)
		if got.name != test.name || got.text() != test.text {
			t.Errorf(
				"summarize = %q %q, want %q %q",
				got.name, got.text(), test.name, test.text,
			)
		}
	}
}

func TestSummarizeStation(t *testing.T) {
	t.Parallel()

	wantSummaries(t, []told{
		{connected(), "Connected", "ocpp1.6"},
		{
			disconnected(1001, "going away"),
			"Disconnected", "close code 1001   going away",
		},
		{
			booted("Evcore", "AC-22"),
			"BootNotification", "Evcore AC-22   Accepted",
		},
		{
			reported(1, faulted, groundFault),
			"StatusNotification", "connector 1   Faulted   GroundFailure",
		},
		{
			reported(1, available, noError),
			"StatusNotification", "connector 1   Available",
		},
	})
}

func TestSummarizeTransaction(t *testing.T) {
	t.Parallel()

	message := "Hello"

	wantSummaries(t, []told{
		{
			metered(2, 1, "22.0", "38"),
			"MeterValues", "connector 2   22.0 kW   SoC 38%",
		},
		{
			&events.Event{Body: &events.Event_MeterValues{
				MeterValues: &events.MeterValues{ConnectorId: 1},
			}},
			"MeterValues", "connector 1",
		},
		{
			&events.Event{Body: &events.Event_StopTransaction{
				StopTransaction: &events.StopTransaction{
					TransactionId: 7, MeterStop: 129600,
					Reason: types.Reason_REASON_EV_DISCONNECTED,
				},
			}},
			"StopTransaction",
			"transaction 7   meterStop 129600 Wh   EVDisconnected",
		},
		{
			&events.Event{Body: &events.Event_DataTransfer{
				DataTransfer: &events.DataTransfer{
					VendorId: "com.example", MessageId: &message,
					Status: types.
						DataTransferStatus_DATA_TRANSFER_STATUS_ACCEPTED,
				},
			}},
			"DataTransfer", "com.example   Hello   Accepted",
		},
		{&events.Event{}, "Unknown event", ""},
	})
}

func TestMeterParts(t *testing.T) {
	t.Parallel()

	const (
		current = types.Measurand_MEASURAND_CURRENT_IMPORT
		ampere  = types.UnitOfMeasure_UNIT_OF_MEASURE_A
	)

	got := meterParts([]*types.MeterValue{{SampledValue: []*types.SampledValue{
		{
			Value: "16", Measurand: current, Unit: ampere,
			Phase: types.Phase_PHASE_L1,
		},
		{Value: "120400"},
		{Value: "3000", Measurand: types.Measurand_MEASURAND_RPM},
		{
			Value:  "BASE64",
			Format: types.ValueFormat_VALUE_FORMAT_SIGNED_DATA,
		},
		{Value: "1", Measurand: current, Unit: ampere},
	}}})

	want := []string{"120400 Wh", "RPM 3000", "SignedData", "1 A"}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("part %d = %q, want %q", index, got[index], want[index])
		}
	}
}
