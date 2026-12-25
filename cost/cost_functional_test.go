//go:build !unit && !integration

package cost_test

import (
	"context"
	"errors"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp201/data"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	"github.com/evcorehq/reference-csms/cost"
	"google.golang.org/grpc"
)

const (
	stationID     = "CS001"
	transactionID = "T1"
	price         = "0.25"
	kWh           = "kWh"
	// begin and end are the register at both ends of a transaction that
	// takes 5 kWh, which cost total.
	begin = "1000"
	end   = "6000"
	total = "1.25"
)

const (
	power = types.
		MeasurandEnumType_MEASURAND_ENUM_TYPE_POWER_ACTIVE_IMPORT
	phaseL1 = types.PhaseEnumType_PHASE_ENUM_TYPE_L1
)

var errEngine = errors.New("engine down")

// event is a TransactionEventRequest.
type event = messages.TransactionEventRequest

// engine has one transaction.
type engine struct {
	err         error
	transaction *data.Transaction
}

func (e engine) GetTransaction(
	_ context.Context,
	request *data.GetTransactionRequest,
	_ ...grpc.CallOption,
) (*data.GetTransactionResponse, error) {
	if request.GetStationId() != stationID ||
		request.GetTransactionId() != transactionID {
		return nil, errEngine
	}

	return &data.GetTransactionResponse{Transaction: e.transaction}, e.err
}

// having returns an engine with the events of the transaction.
func having(started *event, updated ...*event) engine {
	return engine{err: nil, transaction: &data.Transaction{
		TransactionId: transactionID,
		Started:       started,
		Ended:         nil,
		Updated:       updated,
	}}
}

// metered returns an event of the transaction with the sampled values.
func metered(samples ...*types.SampledValueType) *event {
	meterValue := new(types.MeterValueType)
	meterValue.SampledValue = samples

	request := new(event)
	request.TransactionInfo = new(types.TransactionType)
	request.TransactionInfo.TransactionId = transactionID
	request.MeterValue = []*types.MeterValueType{meterValue}

	return request
}

// energy returns a sampled value with the defaults of the spec: the energy
// register, in Wh.
func energy(value string) *types.SampledValueType {
	sample := new(types.SampledValueType)
	sample.Value = value

	return sample
}

// in returns an energy value with a unit and a multiplier.
func in(value, unit string, multiplier int32) *types.SampledValueType {
	sample := energy(value)
	sample.UnitOfMeasure = new(types.UnitOfMeasureType)
	sample.UnitOfMeasure.Unit = &unit
	sample.UnitOfMeasure.Multiplier = &multiplier

	return sample
}

// other returns a value of another measurand, and one of one phase.
func other() []*types.SampledValueType {
	measured, phase := energy("9000"), energy("9000")
	measured.Measurand = power
	phase.Phase = phaseL1

	return []*types.SampledValueType{measured, phase}
}

// calculator returns a Calculator with a price.
func calculator(
	t *testing.T, perKWh string, transactions cost.Transactions,
) *cost.Calculator {
	t.Helper()

	tariff, err := cost.NewTariff(perKWh)
	if err != nil {
		t.Fatal(err)
	}

	return cost.NewCalculator(tariff, transactions)
}

// totalCase is a transaction and its total cost, "" when it is not known.
type totalCase struct {
	ended  *event
	engine engine
	price  string
	want   string
}

func totalCases() map[string]totalCase {
	const (
		wattHour = "Wh"
		milli    = -3
		noScale  = 0
		deka     = 1
		huge     = 1000000
	)

	unreachable := engine{err: errEngine, transaction: nil}
	begun := having(metered(energy(begin)))

	return map[string]totalCase{
		"begin in the first event": {
			metered(energy(end)), begun, price, total,
		},
		"begin in a later event": {
			metered(energy(end)),
			having(metered(), metered(energy("2000"))), price, "1.00",
		},
		"begin and end in the last event": {
			metered(energy(begin), energy("3000")), unreachable, price, "0.50",
		},
		"units": {
			metered(in("6", kWh, noScale)),
			having(metered(in("100", wattHour, deka))), price, total,
		},
		"negative multiplier": {
			metered(in("6000000", wattHour, milli)), begun, price, total,
		},
		"no energy taken": {
			metered(energy(begin)), begun, price, "0.00",
		},
		"free": {metered(), unreachable, "0", "0.00"},
		"no begin": {
			metered(energy(end)), having(metered(other()...)), price, "",
		},
		"no end": {metered(other()...), begun, price, ""},
		"unreachable engine": {
			metered(energy(end)), unreachable, price, "",
		},
		"register that went back": {
			metered(energy("500")), begun, price, "",
		},
		"value that is no number": {
			metered(energy("x")), begun, price, "",
		},
		"unknown unit": {metered(in(end, "J", noScale)), begun, price, ""},
		"huge multiplier": {
			metered(in(end, wattHour, huge)), begun, price, "",
		},
	}
}

// The total cost is the energy of the transaction times the price
// (I03.FR.02), 0.00 when it is free, and not known when a value is missing
// (I03.FR.04).
func TestCalculator_TotalCost(t *testing.T) {
	t.Parallel()

	for name, test := range totalCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, isKnown := calculator(t, test.price, test.engine).
				TotalCost(t.Context(), stationID, test.ended)
			if got != test.want || isKnown != (test.want != "") {
				t.Errorf("TotalCost = %q, %t; want %q",
					got, isKnown, test.want)
			}
		})
	}
}

func TestNewTariff_refuses(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"", "cheap", "-1", "1/3", "1e9", "0x1", ".5", "1.", " 1",
	} {
		_, err := cost.NewTariff(text)
		if !errors.Is(err, cost.ErrInvalidPrice) {
			t.Errorf("NewTariff(%q) error = %v, want %v",
				text, err, cost.ErrInvalidPrice)
		}
	}
}
