//go:build !functional && !integration

package charging_test

import (
	"fmt"

	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/charging"
)

// The station gets the limit that the operator sets in the response to the next
// event of its transaction (use case E16).
func ExampleSessions_SetLimit() {
	maxEnergy := "10000"
	limit := new(types.TransactionLimitType)
	limit.MaxEnergy = &maxEnergy

	// New takes the connection to the engine, which this example does not use.
	sessions := charging.New(nil)
	sessions.SetLimit("CS001", limit)

	event := new(messages.TransactionEventRequest)

	next, _ := sessions.Event("CS001", event, nil)
	fmt.Println(next.GetMaxEnergy())

	next, _ = sessions.Event("CS001", event, nil)
	fmt.Println(next == nil)
	// Output:
	// 10000
	// true
}
