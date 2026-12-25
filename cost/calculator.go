package cost

import (
	"context"
	"math/big"

	"github.com/evcorehq/ocppapi/ocpp201/data"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"google.golang.org/grpc"
)

// Transactions gives the events of a transaction that the engine has. The
// client of its Data API is one.
type Transactions interface {
	GetTransaction(
		ctx context.Context,
		request *data.GetTransactionRequest,
		options ...grpc.CallOption,
	) (*data.GetTransactionResponse, error)
}

// Calculator gives the running and the final cost of transactions. Build it
// with [NewCalculator]. It is safe for concurrent use when its Transactions
// are.
type Calculator struct {
	transactions Transactions
	tariff       Tariff
}

// NewCalculator returns a Calculator that uses tariff.
func NewCalculator(tariff Tariff, transactions Transactions) *Calculator {
	return &Calculator{transactions: transactions, tariff: tariff}
}

// TotalCost returns the cost of the transaction up to event, as a decimal such
// as "1.25": the running cost for an event with eventType Updated, the final
// cost for Ended. It returns false when the cost is not known.
func (c *Calculator) TotalCost(
	ctx context.Context,
	stationID string,
	event *messages.TransactionEventRequest,
) (string, bool) {
	if c.tariff.isFree() {
		return c.tariff.of(new(big.Rat)), true
	}

	last := readings(event)
	if len(last) == none {
		return "", false
	}

	all := append(c.earlier(ctx, stationID, event), last...)
	if len(all) < two {
		return "", false
	}

	energy := new(big.Rat).Sub(all[len(all)-one], all[none])
	if energy.Sign() < none {
		return "", false
	}

	return c.tariff.of(energy), true
}

// The numbers of readings that matter: with none, or with one only, there is no
// difference.
const (
	none = 0
	one  = 1
	two  = 2
)

// earlier returns the readings of the events before event. It returns none
// when the engine does not give them.
func (c *Calculator) earlier(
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
		readings(transaction.GetStarted()),
		readings(transaction.GetUpdated()...)...,
	)
}
