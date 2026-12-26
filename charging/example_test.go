//go:build !functional && !integration

package charging_test

import (
	"fmt"

	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/charging"
)

// A station gets only the limits that it reported in TxCtrlr.SupportedLimits
// (E16.FR.12). Send a GetVariables for that variable through Sessions first.
func ExampleSessions_SetLimit() {
	maxEnergy := "10000"
	limit := new(types.TransactionLimitType)
	limit.MaxEnergy = &maxEnergy

	// New takes the connection to the engine, which this example does not use.
	sessions := charging.New(nil)

	err := sessions.SetLimit("CS001", limit)
	fmt.Println(err)
	// Output:
	// the station did not report this limit in TxCtrlr.SupportedLimits
}
