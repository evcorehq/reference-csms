//go:build !unit && !integration

package cost_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/reference-csms/cost"
)

// A transaction took 5 kWh. The engine has its first event, with the meter
// value at the start.
func ExampleCalculator201_TotalCost() {
	tariff, err := cost.NewTariff("0.25")
	if err != nil {
		fmt.Println(err)

		return
	}

	engine := having(metered(energy("1000")))
	ended := metered(energy("6000"))

	total, isKnown := cost.NewCalculator201(tariff, engine).
		TotalCost(context.Background(), stationID, ended)
	fmt.Println(total, isKnown)
	// Output: 1.25 true
}
