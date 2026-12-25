//go:build !unit && !integration

package ocpp16_test

import (
	"context"
	"errors"
	"testing"

	apidecider "github.com/evcorehq/ocppapi/ocpp16/decider"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/decider/ocpp16"
	"github.com/evcorehq/reference-csms/token"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The station, connector and token of the tests.
const (
	stationID   = "CP001"
	connectorID = 1
	acceptedTag = "ACCEPTED"
)

var errStore = errors.New("store down")

// failingStore is a token.Store whose Get fails.
type failingStore struct {
	token.MemoryStore
}

func (*failingStore) Get(context.Context, token.ID) (token.Token, error) {
	return token.Token{}, errStore
}

// newServer returns a Server on an in-memory token table with one token of
// each status.
func newServer(t *testing.T) *ocpp16.Server {
	t.Helper()

	var tokens token.MemoryStore

	rows := []token.Token{
		{
			ID:      acceptedTag,
			Status:  token.StatusAccepted,
			GroupID: "",
			Account: token.Account{},
		},
		{
			ID:      "BLOCKED",
			Status:  token.StatusBlocked,
			GroupID: "",
			Account: token.Account{},
		},
		{
			ID:      "EXPIRED",
			Status:  token.StatusExpired,
			GroupID: "",
			Account: token.Account{},
		},
		{
			ID:      "INVALID",
			Status:  token.StatusInvalid,
			GroupID: "",
			Account: token.Account{},
		},
	}

	for _, row := range rows {
		err := tokens.Put(t.Context(), row)
		if err != nil {
			t.Fatal(err)
		}
	}

	return ocpp16.NewServer(decider.New(&tokens, new(boot.MemoryStore)), nil)
}

// idTagStatuses returns each idTag to the AuthorizationStatus (OCPP 1.6
// section 7.2) the Server must answer. idTag is case insensitive (section
// 7.28), and an idTag the table does not hold is Invalid.
func idTagStatuses() map[string]types.AuthorizationStatus {
	return map[string]types.AuthorizationStatus{
		acceptedTag: types.AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED,
		"accepted":  types.AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED,
		"BLOCKED":   types.AuthorizationStatus_AUTHORIZATION_STATUS_BLOCKED,
		"EXPIRED":   types.AuthorizationStatus_AUTHORIZATION_STATUS_EXPIRED,
		"INVALID":   types.AuthorizationStatus_AUTHORIZATION_STATUS_INVALID,
		"UNKNOWN":   types.AuthorizationStatus_AUTHORIZATION_STATUS_INVALID,
	}
}

// idTagCall is one of the three operations that answer idTagInfo.
type idTagCall func(
	ctx context.Context,
	server *ocpp16.Server,
	idTag string,
) (*types.IdTagInfo, error)

// idTagCalls returns Authorize (section 4.1), StartTransaction (section 4.8)
// and StopTransaction (section 4.10).
func idTagCalls() map[string]idTagCall {
	return map[string]idTagCall{
		"Authorize": func(
			ctx context.Context, server *ocpp16.Server, idTag string,
		) (*types.IdTagInfo, error) {
			answer, err := server.Authorize(ctx, &apidecider.AuthorizeRequest{
				StationId: stationID, IdTag: idTag,
			})

			return answer.GetIdTagInfo(), err
		},
		"StartTransaction": func(
			ctx context.Context, server *ocpp16.Server, idTag string,
		) (*types.IdTagInfo, error) {
			//nolint:exhaustruct_v5 // the fields the Server reads
			answer, err := server.StartTransaction(
				ctx, &apidecider.StartTransactionRequest{
					StationId:   stationID,
					IdTag:       idTag,
					ConnectorId: connectorID,
				},
			)

			return answer.GetIdTagInfo(), err
		},
		"StopTransaction": func(
			ctx context.Context, server *ocpp16.Server, idTag string,
		) (*types.IdTagInfo, error) {
			//nolint:exhaustruct_v5 // the fields the Server reads
			answer, err := server.StopTransaction(
				ctx, &apidecider.StopTransactionRequest{
					StationId: stationID, IdTag: idTag,
				},
			)

			return answer.GetIdTagInfo(), err
		},
	}
}

func TestIdTagInfo(t *testing.T) {
	t.Parallel()

	server := newServer(t)

	for name, call := range idTagCalls() {
		for idTag, want := range idTagStatuses() {
			info, err := call(t.Context(), server, idTag)
			checkIDTagInfo(t, name+"("+idTag+")", info, err, want)
		}
	}
}

// checkIDTagInfo checks that info has status want and no optional field.
func checkIDTagInfo(
	t *testing.T,
	call string,
	info *types.IdTagInfo,
	err error,
	want types.AuthorizationStatus,
) {
	t.Helper()

	if err != nil || info.GetStatus() != want {
		t.Errorf("%s = %v, %v; want %v", call, info.GetStatus(), err, want)
	}

	if info.GetExpiryDate() != nil || info.ParentIdTag != nil {
		t.Errorf("%s: idTagInfo %v sets an optional field", call, info)
	}
}

func TestIdTagInfoErrors(t *testing.T) {
	t.Parallel()

	broken := ocpp16.NewServer(
		decider.New(new(failingStore), new(boot.MemoryStore)), nil,
	)

	for name, call := range idTagCalls() {
		// A failing token table is Unavailable, so the engine sends its
		// fallback (ADR 0017) and never a guessed status.
		_, err := call(t.Context(), broken, acceptedTag)
		if status.Code(err) != codes.Unavailable {
			t.Errorf("%s on a failing store: error = %v; want Unavailable",
				name, err)
		}

		_, err = call(t.Context(), newServer(t), "")
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s with an empty idTag: error = %v; want InvalidArgument",
				name, err)
		}
	}
}

// The answer of a Charge Point that boots is the one the operator set, or
// Accepted with a heartbeat interval (OCPP 1.6 sections 4.2 and 6.3).
func TestBootNotification(t *testing.T) {
	t.Parallel()

	const interval = 5

	boots := new(boot.MemoryStore)
	server := ocpp16.NewServer(decider.New(new(token.MemoryStore), boots), nil)

	for want, answer := range map[types.RegistrationStatus]boot.Answer{
		types.RegistrationStatus_REGISTRATION_STATUS_ACCEPTED: boot.Default(),
		types.RegistrationStatus_REGISTRATION_STATUS_PENDING: {
			Status: boot.StatusPending, Interval: interval,
		},
		types.RegistrationStatus_REGISTRATION_STATUS_REJECTED: {
			Status: boot.StatusRejected, Interval: interval,
		},
	} {
		_ = boots.Put(t.Context(), stationID, answer)

		//nolint:exhaustruct_v5 // the required fields of BootNotification.req
		got, err := server.BootNotification(
			t.Context(), &apidecider.BootNotificationRequest{
				StationId:         stationID,
				ChargePointModel:  "Model",
				ChargePointVendor: "Vendor",
			},
		)
		if err != nil || got.GetStatus() != want ||
			got.GetInterval() != answer.Interval {
			t.Errorf("BootNotification = %v, %v; want %v", got, err, answer)
		}
	}
}

// failingBoots is a boot.Store whose Get fails.
type failingBoots struct {
	boot.MemoryStore
}

func (*failingBoots) Get(context.Context, string) (boot.Answer, error) {
	return boot.Answer{}, errStore
}

func TestBootNotification_StoreFails(t *testing.T) {
	t.Parallel()

	server := ocpp16.NewServer(
		decider.New(new(token.MemoryStore), new(failingBoots)), nil,
	)

	_, err := server.BootNotification(
		t.Context(), new(apidecider.BootNotificationRequest),
	)
	if status.Code(err) != codes.Unavailable {
		t.Errorf("BootNotification error = %v; want Unavailable", err)
	}
}

// The group of a token is its parentIdTag, when OCPP 1.6 can hold it (section
// 7.15: 20 characters).
func TestParentIdTag(t *testing.T) {
	t.Parallel()

	var tokens token.MemoryStore

	server := ocpp16.NewServer(
		decider.New(&tokens, new(boot.MemoryStore)), nil,
	)

	for group, want := range map[token.ID]string{
		"FLEET":                 "FLEET",
		"FLEET-OF-20-CHARACTER": "",
	} {
		_ = tokens.Put(t.Context(), token.Token{
			ID:      acceptedTag,
			Status:  token.StatusAccepted,
			GroupID: group,
			Account: token.Account{},
		})

		answer, err := server.Authorize(
			t.Context(), &apidecider.AuthorizeRequest{
				StationId: stationID, IdTag: acceptedTag,
			},
		)

		got := answer.GetIdTagInfo().GetParentIdTag()
		if err != nil || got != want {
			t.Errorf("group %s: parentIdTag = %q, %v; want %q",
				group, got, err, want)
		}
	}
}

// With no implementation for the vendorId, the recipient answers
// UnknownVendorId and leaves data out (OCPP 1.6 section 4.3).
func TestDataTransfer(t *testing.T) {
	t.Parallel()

	data := "payload"

	//nolint:exhaustruct_v5 // the fields of DataTransfer.req
	answer, err := newServer(t).DataTransfer(
		t.Context(), &apidecider.DataTransferRequest{
			StationId: stationID,
			VendorId:  "com.example",
			Data:      &data,
		},
	)

	unknown := types.DataTransferStatus_DATA_TRANSFER_STATUS_UNKNOWN_VENDOR_ID
	if err != nil || answer.GetStatus() != unknown || answer.Data != nil {
		t.Errorf("DataTransfer = %v, %v; want UnknownVendorId, no data",
			answer, err)
	}
}

// signer is a Signer that accepts one csr.
type signer struct{}

const goodCSR = "good"

func (signer) SignCertificate(_ context.Context, station, csr string) error {
	if station != stationID || csr != goodCSR {
		return errStore
	}

	return nil
}

// The Signer decides the status of SignCertificate.conf. Without a Signer the
// CSMS cannot process the request (OCPP 1.6 Security Whitepaper, A02.FR.11
// and A02.FR.12).
func TestSignCertificate(t *testing.T) {
	t.Parallel()

	const (
		accepted = apidecider.
				GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_ACCEPTED
		rejected = apidecider.
				GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED
	)

	var tokens token.MemoryStore

	for name, test := range map[string]struct {
		signer ocpp16.Signer
		csr    string
		want   apidecider.GenericStatusEnumType
	}{
		"accepted":  {signer{}, goodCSR, accepted},
		"refused":   {signer{}, "bad", rejected},
		"no signer": {nil, goodCSR, rejected},
	} {
		server := ocpp16.NewServer(
			decider.New(&tokens, new(boot.MemoryStore)), test.signer,
		)

		answer, err := server.SignCertificate(
			t.Context(), &apidecider.SignCertificateRequest{
				StationId: stationID, Csr: test.csr,
			},
		)
		if err != nil || answer.GetStatus() != test.want {
			t.Errorf("%s: SignCertificate = %v, %v; want %v",
				name, answer, err, test.want)
		}
	}
}
