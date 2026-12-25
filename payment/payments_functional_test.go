//go:build !unit && !integration

package payment_test

import (
	"context"
	"errors"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/payment"
	"google.golang.org/grpc"
)

const (
	stationID = "CS001"
	evseID    = 2
	digits    = "1234"
	reference = "PSP-1"
	amount    = "18.15"
	ownCost   = "1.25"
)

const (
	startAccepted = types.RequestStartStopStatusEnumType_REQUEST_START_STOP_STATUS_ENUM_TYPE_ACCEPTED
	startRejected = types.RequestStartStopStatusEnumType_REQUEST_START_STOP_STATUS_ENUM_TYPE_REJECTED
)

var errEngine = errors.New("engine down")

// engine answers RequestStartTransaction with status or err.
type engine struct {
	grpc.ClientConnInterface

	err     error
	request *command.RequestStartTransactionRequest
	status  types.RequestStartStopStatusEnumType
}

func (e *engine) Invoke(
	_ context.Context, _ string, request, response any, _ ...grpc.CallOption,
) error {
	sent, isRequest := request.(*command.RequestStartTransactionRequest)
	if isRequest {
		e.request = sent
	}

	answer, isAnswer := response.(*command.RequestStartTransactionResponse)
	if isAnswer {
		answer.Status = e.status
	}

	return e.err
}

// limits keeps the limit of each payment.
type limits map[string]*types.TransactionLimitType

func (l limits) ExpectPayment(
	_, idToken string, limit *types.TransactionLimitType,
) {
	l[idToken] = limit
}

func order() payment.Order {
	cost := "50"

	return payment.Order{
		StationID:       stationID,
		EVSEID:          evseID,
		CardLast4Digits: digits,
		Limit:           &types.TransactionLimitType{MaxCost: &cost},
	}
}

// The transaction of a payment has its reference as idToken (C24.FR.01), and
// its limit waits for it (C24.FR.02).
func TestStart(t *testing.T) {
	t.Parallel()

	server := &engine{status: startAccepted}
	kept := limits{}
	payments := payment.New(server, kept, "")

	started, err := payments.Start(t.Context(), order())
	if err != nil || started.Status != payment.Authorized {
		t.Fatalf("Start = %v, %v; want Authorized", started, err)
	}

	idToken := server.request.GetIdToken()
	if server.request.GetStationId() != stationID ||
		server.request.GetEvseId() != evseID ||
		idToken.GetIdToken() != started.Reference ||
		idToken.GetType() != "DirectPayment" ||
		idToken.GetAdditionalInfo()[0].GetAdditionalIdToken() != digits ||
		idToken.GetAdditionalInfo()[0].GetType() != "CardLast4Digits" {
		t.Errorf("request = %v", server.request)
	}

	if kept[started.Reference].GetMaxCost() != "50" {
		t.Errorf("limits = %v; want the limit of the order", kept)
	}
}

// A payment without a transaction is Canceled.
func TestStart_Refused(t *testing.T) {
	t.Parallel()

	for want, server := range map[error]*engine{
		payment.ErrRejected: {status: startRejected},
		errEngine:           {err: errEngine},
	} {
		payments := payment.New(server, limits{}, "")

		started, err := payments.Start(t.Context(), order())
		if !errors.Is(err, want) || started.Status != payment.Canceled {
			t.Errorf("Start = %v, %v; want Canceled, %v", started, err, want)
		}

		kept, _ := payments.Get(started.Reference)
		if kept.Status != payment.Canceled {
			t.Errorf("Get = %v; want Canceled", kept)
		}
	}
}

// The CSMS settles the cost of the station, or else its own (C21.FR.05).
func TestEnd(t *testing.T) {
	t.Parallel()

	payments := payment.New(new(engine), limits{}, "")
	event := new(messages.TransactionEventRequest)
	event.IdToken = &types.IdTokenType{
		IdToken: reference, Type: payment.DirectPayment,
	}

	payments.End(event, ownCost)

	got, _ := payments.Get("psp-1")
	if got.Status != payment.Settled || got.Amount != ownCost {
		t.Errorf("payment = %v; want Settled 1.25", got)
	}

	total := amount
	event.CostDetails = &types.CostDetailsType{
		TotalCost: &types.TotalCostType{
			Total: &types.TotalPriceType{InclTax: &total},
		},
	}
	payments.End(event, ownCost)

	got, _ = payments.Get(reference)
	if got.Amount != amount {
		t.Errorf("payment = %v; want %s", got, amount)
	}
}

// The CSMS gives the receipt of a settled payment when the station has none
// (C21.FR.03).
func TestNotify(t *testing.T) {
	t.Parallel()

	receipt := "https://example.com/r"

	for _, test := range []struct {
		receiptURL *string
		want       payment.Status
		status     types.PaymentStatusEnumType
		isReceipt  bool
	}{
		{nil, payment.Settled, types.PaymentStatusEnumType_PAYMENT_STATUS_ENUM_TYPE_SETTLED, true},
		{&receipt, payment.Settled, types.PaymentStatusEnumType_PAYMENT_STATUS_ENUM_TYPE_SETTLED, false},
		{nil, payment.Canceled, types.PaymentStatusEnumType_PAYMENT_STATUS_ENUM_TYPE_CANCELED, false},
		{nil, payment.Rejected, types.PaymentStatusEnumType_PAYMENT_STATUS_ENUM_TYPE_REJECTED, false},
		{nil, payment.Failed, types.PaymentStatusEnumType_PAYMENT_STATUS_ENUM_TYPE_FAILED, false},
	} {
		payments := payment.New(new(engine), limits{}, "")
		isReceipt := payments.Notify(&messages.NotifySettlementRequest{
			PspRef:           reference,
			Status:           test.status,
			SettlementAmount: amount,
			ReceiptUrl:       test.receiptURL,
		})

		got, _ := payments.Get(reference)
		if isReceipt != test.isReceipt || got.Status != test.want ||
			got.Amount != amount {
			t.Errorf("Notify(%v) = %v, %v; want %v, %v",
				test.status, isReceipt, got, test.isReceipt, test.want)
		}
	}
}

func TestReceiptURL(t *testing.T) {
	t.Parallel()

	got := payment.New(new(engine), limits{}, "https://example.com/").
		ReceiptURL("a/b")
	if got != "https://example.com/receipts/a%2Fb" {
		t.Errorf("ReceiptURL = %q", got)
	}

	got = payment.New(new(engine), limits{}, "").ReceiptURL(reference)
	if got != "" {
		t.Errorf("ReceiptURL without an address = %q; want none", got)
	}
}
