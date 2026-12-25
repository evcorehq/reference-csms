//go:build !unit && !integration

package cost_test

import (
	"context"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp21/data"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/cost"
	"google.golang.org/grpc"
)

// engine21 has one transaction of OCPP 2.1, or fails with err.
type engine21 struct {
	err     error
	started *messages.TransactionEventRequest
}

func (e engine21) GetTransaction(
	context.Context,
	*data.GetTransactionRequest,
	...grpc.CallOption,
) (*data.GetTransactionResponse, error) {
	return &data.GetTransactionResponse{Transaction: &data.Transaction{
		TransactionId: transactionID,
		Started:       e.started,
		Ended:         nil,
		Updated:       nil,
	}}, e.err
}

// metered21 returns an event with the energy register, and with a value of one
// phase that does not count.
func metered21(value string) *messages.TransactionEventRequest {
	register, phase := new(types.SampledValueType), new(types.SampledValueType)
	register.Value = value
	phase.Value = "9000"
	phase.Phase = types.PhaseEnumType_PHASE_ENUM_TYPE_L1

	meterValue := new(types.MeterValueType)
	meterValue.SampledValue = []*types.SampledValueType{register, phase}

	event := new(messages.TransactionEventRequest)
	event.MeterValue = []*types.MeterValueType{meterValue}

	return event
}

// OCPP 2.1 has the rules of OCPP 2.0.1 for the total cost (I02.FR.01,
// I03.FR.02 and I03.FR.04).
func TestCalculator21_TotalCost(t *testing.T) {
	t.Parallel()

	tariff, err := cost.NewTariff(price)
	if err != nil {
		t.Fatal(err)
	}

	for want, engine := range map[string]engine21{
		total: {err: nil, started: metered21(begin)},
		"":    {err: errEngine, started: nil},
	} {
		got, isKnown := cost.NewCalculator21(tariff, engine).
			TotalCost(t.Context(), stationID, metered21(end))
		if got != want || isKnown != (want != "") {
			t.Errorf("TotalCost = %q, %t; want %q", got, isKnown, want)
		}
	}
}
