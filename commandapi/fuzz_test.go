//go:build !functional && !integration

package commandapi

import (
	"testing"

	"github.com/evcorehq/ocppapi/ocpp16/command"
)

// FuzzReadReq checks readReq on any body, as the API passes it every
// request body. It must never panic, and a body it accepts must leave the
// station id unset, since the path gives it.
func FuzzReadReq(f *testing.F) {
	seeds := []string{
		`{"connectorId":1,"idTag":"04A2B3C4"}`,
		`{"idTag":"A","chargingProfile":{` +
			`"chargingProfilePurpose":"TxProfile",` +
			`"chargingSchedule":{"chargingRateUnit":"W",` +
			`"chargingSchedulePeriod":[{"startPeriod":0,"limit":1.5}]}}}`,
		`{"stationId":"CP"}`,
		`{"station_id":"CP"}`,
		`[]`,
		`"x"`,
		`{} {}`,
		`{`,
		``,
		`null`,
		`{"idTag":1e999}`,
		`{"chargingProfile":[{}]}`,
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, body string) {
		//nolint:exhaustruct_v5 // an empty request
		message := &command.RemoteStartTransactionRequest{}

		err := readReq([]byte(body), message)
		if err == nil && message.GetStationId() != "" {
			t.Fatalf("readReq(%q) set the station id %q",
				body, message.GetStationId())
		}
	})
}
