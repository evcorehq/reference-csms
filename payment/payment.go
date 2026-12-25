package payment

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/grpc"
)

// DirectPayment is the type of an idToken that is the reference of a payment.
const DirectPayment = "DirectPayment"

// cardDigits is the type of the additionalInfo with the last digits of the
// payment card.
const cardDigits = "CardLast4Digits"

// ErrRejected is returned by [Payments.Start] when the station refuses the
// transaction.
var ErrRejected = errors.New("payment: the station rejected the transaction")

// Status is the state of a payment.
type Status string

// The states of a payment. The last four are those of a settlement
// (PaymentStatusEnumType).
const (
	// Authorized: the amount is reserved and the transaction can run.
	Authorized Status = "Authorized"
	// Settled: the cost of the transaction is paid.
	Settled Status = "Settled"
	// Canceled: the reserved amount is free again, with no cost.
	Canceled Status = "Canceled"
	// Rejected: the payment service provider refused the settlement.
	Rejected Status = "Rejected"
	// Failed: the settlement failed.
	Failed Status = "Failed"
)

// Order is what a driver pays for.
type Order struct {
	// Limit is the limit of the transaction.
	Limit *types.TransactionLimitType
	// StationID is the station.
	StationID string
	// CardLast4Digits holds the last digits of the card, or is empty.
	CardLast4Digits string
	// EVSEID is the EVSE.
	EVSEID int32
}

// Payment is one payment.
type Payment struct {
	// Reference is the reference of the payment service provider. It is the
	// idToken of the transaction.
	Reference string
	// Amount is what the driver paid, as a decimal, or empty.
	Amount string
	// Status is the state.
	Status Status
}

// Limits takes the limit of the transaction that a payment starts. A
// charging.Sessions is one.
type Limits interface {
	ExpectPayment(
		stationID, idToken string, limit *types.TransactionLimitType,
	)
}

// oneStart is the step between two values of remoteStartId.
const oneStart = 1

// Payments holds the payments. Build it with [New]. It is safe for concurrent
// use.
type Payments struct {
	commands  command.CommandServiceClient
	limits    Limits
	publicURL string
	payments  sync.Map
	starts    atomic.Int32
}

// New returns a Payments that starts the transactions through engine, a
// connection to the APIs of the engine, and gives their limits to limits.
// publicURL is the address of the pages of the CSMS for a driver, or empty.
func New(
	engine grpc.ClientConnInterface,
	limits Limits,
	publicURL string,
) *Payments {
	return &Payments{
		commands:  command.NewCommandServiceClient(engine),
		limits:    limits,
		publicURL: strings.TrimSuffix(publicURL, "/"),
		payments:  sync.Map{},
		starts:    atomic.Int32{},
	}
}

// ReceiptURL returns the address of the receipt of a payment (C21.FR.03), or ""
// when the CSMS has no public address.
func (p *Payments) ReceiptURL(reference string) string {
	if p.publicURL == "" {
		return ""
	}

	return p.publicURL + "/receipts/" + url.PathEscape(reference)
}

// Start authorizes a payment and starts its transaction on the station with
// RequestStartTransaction (C24.FR.01 and C25.FR.23). It returns [ErrRejected]
// when the station refuses, and the error of the engine, wrapped, when the
// station does not get the request.
func (p *Payments) Start(
	ctx context.Context,
	order Order,
) (Payment, error) {
	payment := Payment{
		Reference: rand.Text(), Amount: "", Status: Authorized,
	}

	idToken := new(types.IdTokenType)
	idToken.IdToken = payment.Reference
	idToken.Type = DirectPayment

	if order.CardLast4Digits != "" {
		info := new(types.AdditionalInfoType)
		info.AdditionalIdToken = order.CardLast4Digits
		info.Type = cardDigits
		idToken.AdditionalInfo = []*types.AdditionalInfoType{info}
	}

	request := new(command.RequestStartTransactionRequest)
	request.StationId = order.StationID
	request.EvseId = &order.EVSEID
	request.IdToken = idToken
	request.RemoteStartId = p.starts.Add(oneStart)

	// The transaction can start before the response comes.
	p.limits.ExpectPayment(order.StationID, payment.Reference, order.Limit)
	p.keep(payment)

	answer, err := p.commands.RequestStartTransaction(ctx, request)
	if err == nil && answer.GetStatus() != startAccepted {
		err = ErrRejected
	}

	if err != nil {
		payment.Status = Canceled
		p.keep(payment)

		return payment, fmt.Errorf("payment: start transaction: %w", err)
	}

	return payment, nil
}

// End settles the payment of a transaction that ended with idToken (C21.FR.05,
// C24.FR.10 and C25.FR.40). The amount is the cost that the station calculated,
// or else totalCost, the one of the CSMS.
func (p *Payments) End(
	event *messages.TransactionEventRequest,
	totalCost string,
) {
	amount := event.GetCostDetails().GetTotalCost().GetTotal().GetInclTax()
	if amount == "" {
		amount = totalCost
	}

	p.keep(Payment{
		Reference: event.GetIdToken().GetIdToken(),
		Amount:    amount,
		Status:    Settled,
	})
}

// Notify keeps the settlement that a station did (C21.FR.02, C22 and C20). It
// reports whether the CSMS gives the receipt: when the payment is settled and
// the station has no receipt (C21.FR.03).
func (p *Payments) Notify(request *messages.NotifySettlementRequest) bool {
	settled := statusOf(request.GetStatus())

	p.keep(Payment{
		Reference: request.GetPspRef(),
		Amount:    request.GetSettlementAmount(),
		Status:    settled,
	})

	return settled == Settled && request.GetReceiptUrl() == ""
}

// Get returns the payment with a reference, ignoring case.
func (p *Payments) Get(reference string) (Payment, bool) {
	kept, _ := p.payments.Load(strings.ToLower(reference))
	payment, isKnown := kept.(Payment)

	return payment, isKnown
}

func (p *Payments) keep(payment Payment) {
	p.payments.Store(strings.ToLower(payment.Reference), payment)
}

// The statuses of the messages about payments.
//
//nolint:revive // the generated names are long
const (
	startAccepted = types.
			RequestStartStopStatusEnumType_REQUEST_START_STOP_STATUS_ENUM_TYPE_ACCEPTED
	stationSettled  = types.PaymentStatusEnumType_PAYMENT_STATUS_ENUM_TYPE_SETTLED
	stationCanceled = types.PaymentStatusEnumType_PAYMENT_STATUS_ENUM_TYPE_CANCELED
	stationRejected = types.PaymentStatusEnumType_PAYMENT_STATUS_ENUM_TYPE_REJECTED
)

// statusOf returns the Status for the status of a settlement.
func statusOf(status types.PaymentStatusEnumType) Status {
	//nolint:exhaustive // every other status takes the default: Failed
	switch status {
	case stationSettled:
		return Settled
	case stationCanceled:
		return Canceled
	case stationRejected:
		return Rejected
	default:
		return Failed
	}
}
