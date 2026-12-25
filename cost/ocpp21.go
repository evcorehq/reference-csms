package cost

import (
	"context"
	"math/big"

	"github.com/evcorehq/ocppapi/ocpp21/data"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/grpc"
)

// Transactions21 gives the events of a transaction of OCPP 2.1 that the
// engine has. The client of its Data API is one.
type Transactions21 interface {
	GetTransaction(
		ctx context.Context,
		request *data.GetTransactionRequest,
		options ...grpc.CallOption,
	) (*data.GetTransactionResponse, error)
}

// Calculator21 gives the running and the final cost of transactions of OCPP
// 2.1. Build it with [NewCalculator21]. It is safe for concurrent use when
// its Transactions21 are.
type Calculator21 struct {
	transactions Transactions21
	tariff       Tariff
}

// NewCalculator21 returns a Calculator21 that uses tariff.
func NewCalculator21(
	tariff Tariff,
	transactions Transactions21,
) *Calculator21 {
	return &Calculator21{transactions: transactions, tariff: tariff}
}

// TotalCost returns the cost of the transaction up to event, as a decimal such
// as "1.25": the running cost for an event with eventType Updated, the final
// cost for Ended. It returns false when the cost is not known.
func (c *Calculator21) TotalCost(
	ctx context.Context,
	stationID string,
	event *messages.TransactionEventRequest,
) (string, bool) {
	return c.tariff.total(readings21(event), func() []*big.Rat {
		return c.earlier(ctx, stationID, event)
	})
}

// earlier returns the readings of the events before event. It returns none
// when the engine does not give them.
func (c *Calculator21) earlier(
	ctx context.Context,
	stationID string,
	event *messages.TransactionEventRequest,
) []*big.Rat {
	answer, err := c.transactions.GetTransaction(
		ctx, &data.GetTransactionRequest{
			StationId:     stationID,
			TransactionId: event.GetTransactionInfo().GetTransactionId(),
		},
	)
	if err != nil {
		return nil
	}

	transaction := answer.GetTransaction()

	return append(
		readings21(transaction.GetStarted()),
		readings21(transaction.GetUpdated()...)...,
	)
}

// readings21 returns the values of the energy register in the events, in Wh
// and in the order of the events.
func readings21(events ...*messages.TransactionEventRequest) []*big.Rat {
	found := []*big.Rat{}

	for _, event := range events {
		for _, meterValue := range event.GetMeterValue() {
			found = append(found, energies21(meterValue)...)
		}
	}

	return found
}

// energies21 returns the values of the energy register of all phases in
// meterValue, in Wh.
func energies21(meterValue *types.MeterValueType) []*big.Rat {
	found := []*big.Rat{}

	for _, sample := range meterValue.GetSampledValue() {
		if !isRegister21(sample) {
			continue
		}

		unit := sample.GetUnitOfMeasure()

		energy := energyOf(
			sample.GetValue(), unit.GetUnit(), unit.GetMultiplier(),
		)
		if energy != nil {
			found = append(found, energy)
		}
	}

	return found
}

// isRegister21 reports whether sample is a value of the energy register of
// all phases. A sampled value without a measurand is one (SampledValueType,
// field measurand).
func isRegister21(sample *types.SampledValueType) bool {
	const register = types.
		MeasurandEnumType_MEASURAND_ENUM_TYPE_ENERGY_ACTIVE_IMPORT_REGISTER

	isRegister := sample.GetMeasurand() == register ||
		sample.GetMeasurand() ==
			types.MeasurandEnumType_MEASURAND_ENUM_TYPE_UNSPECIFIED

	return isRegister && sample.GetPhase() ==
		types.PhaseEnumType_PHASE_ENUM_TYPE_UNSPECIFIED
}
