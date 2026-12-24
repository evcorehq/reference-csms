//go:build !functional && !integration

package fleet_test

import (
	"fmt"

	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/reference-csms/fleet"
)

func ExampleLog() {
	log := fleet.NewLog(1000)

	connected := &events.Event{
		EventId:   "1",
		StationId: "CP001",
		Body: &events.Event_Connected{
			Connected: &events.Connected{Subprotocol: "ocpp1.6"},
		},
	}

	fmt.Println(log.Append(connected))
	fmt.Println(log.Append(connected)) // delivered twice

	for _, station := range log.Now().Stations() {
		fmt.Println(station.ID, station.Connected, station.Subprotocol)
	}

	fmt.Println(log.LastEventID())
	// Output:
	// true
	// false
	// CP001 true ocpp1.6
	// 1
}
