//go:build !unit && !integration

package cost_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocppapi/ocpp201/data"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	"github.com/evcorehq/reference-csms/cost"
	"google.golang.org/grpc"
)

// meterAtStart answers as the Data API of the engine for one transaction. A
// program uses the client of that API.
type meterAtStart struct{ value string }

func (m meterAtStart) GetTransaction(
	context.Context, *data.GetTransactionRequest, ...grpc.CallOption,
) (*data.GetTransactionResponse, error) {
	started := new(data.Transaction)
	started.Started = eventWithMeter(m.value)

	return &data.GetTransactionResponse{Transaction: started}, nil
}

// eventWithMeter returns an event of transaction T1 with the energy register,
// in Wh.
func eventWithMeter(value string) *messages.TransactionEventRequest {
	sample := new(types.SampledValueType)
	sample.Value = value

	meter := new(types.MeterValueType)
	meter.SampledValue = []*types.SampledValueType{sample}

	event := new(messages.TransactionEventRequest)
	event.TransactionInfo = new(types.TransactionType)
	event.TransactionInfo.TransactionId = "T1"
	event.MeterValue = []*types.MeterValueType{meter}

	return event
}

// A transaction took 5 kWh. The engine has its first event, with the meter
// value at the start.
func ExampleCalculator201_TotalCost() {
	tariff, err := cost.NewTariff("0.25")
	if err != nil {
		fmt.Println(err)

		return
	}

	engine := meterAtStart{value: "1000"}

	total, isKnown := cost.NewCalculator201(tariff, engine).
		TotalCost(context.Background(), "CS001", eventWithMeter("6000"))
	fmt.Println(total, isKnown)
	// Output: 1.25 true
}
