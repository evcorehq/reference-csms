//go:build !unit && !integration

package ocpp21_test

import (
	"context"
	"errors"
	"testing"

	apidecider "github.com/evcorehq/ocppapi/ocpp21/decider"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/decider/ocpp21"
	"github.com/evcorehq/reference-csms/token"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The station, token and group of the tests.
const (
	stationID     = "CS001"
	acceptedToken = "ACCEPTED"
	blockedToken  = "BLOCKED"
	group         = "FLEET"
)

// The types of the idTokens of the tests.
const (
	rfid = "ISO14443"
	none = "NoAuthorization"
)

// The statuses that the tests want.
const tokenAccepted = types.
	AuthorizationStatusEnumType_AUTHORIZATION_STATUS_ENUM_TYPE_ACCEPTED

const tokenBlocked = types.
	AuthorizationStatusEnumType_AUTHORIZATION_STATUS_ENUM_TYPE_BLOCKED

const tokenExpired = types.
	AuthorizationStatusEnumType_AUTHORIZATION_STATUS_ENUM_TYPE_EXPIRED

const tokenInvalid = types.
	AuthorizationStatusEnumType_AUTHORIZATION_STATUS_ENUM_TYPE_INVALID

const tokenUnknown = types.
	AuthorizationStatusEnumType_AUTHORIZATION_STATUS_ENUM_TYPE_UNKNOWN

const bootAccepted = types.
	RegistrationStatusEnumType_REGISTRATION_STATUS_ENUM_TYPE_ACCEPTED

const bootPending = types.
	RegistrationStatusEnumType_REGISTRATION_STATUS_ENUM_TYPE_PENDING

const bootRejected = types.
	RegistrationStatusEnumType_REGISTRATION_STATUS_ENUM_TYPE_REJECTED

const unknownVendorID = types.
	DataTransferStatusEnumType_DATA_TRANSFER_STATUS_ENUM_TYPE_UNKNOWN_VENDOR_ID

var errStore = errors.New("store down")

// failingTokens is a token.Store whose Get fails.
type failingTokens struct {
	token.MemoryStore
}

func (*failingTokens) Get(context.Context, token.ID) (token.Token, error) {
	return token.Token{}, errStore
}

// failingBoots is a boot.Store whose Get fails.
type failingBoots struct {
	boot.MemoryStore
}

func (*failingBoots) Get(context.Context, string) (boot.Answer, error) {
	return boot.Answer{}, errStore
}

// failingServer returns a Server whose stores fail.
func failingServer() *ocpp21.Server {
	return ocpp21.NewServer(
		decider.New(new(failingTokens), new(failingBoots)), ocpp21.Services{},
	)
}

// tokenOf returns a token without an account.
func tokenOf(
	tokenID token.ID,
	answer token.Status,
	group token.ID,
) token.Token {
	return token.Token{
		ID: tokenID, Status: answer, GroupID: group,
		Account: token.Account{},
	}
}

// newServer returns a Server on an in-memory token table with one token of
// each status. The accepted one is in a group.
func newServer(t *testing.T) *ocpp21.Server {
	t.Helper()

	var tokens token.MemoryStore

	for _, row := range []token.Token{
		tokenOf(acceptedToken, token.StatusAccepted, group),
		tokenOf(blockedToken, token.StatusBlocked, ""),
		tokenOf("EXPIRED", token.StatusExpired, ""),
		tokenOf("INVALID", token.StatusInvalid, ""),
	} {
		err := tokens.Put(t.Context(), row)
		if err != nil {
			t.Fatal(err)
		}
	}

	return ocpp21.NewServer(
		decider.New(&tokens, new(boot.MemoryStore)), ocpp21.Services{},
	)
}

// idToken returns an IdTokenType.
func idToken(text, kind string) *types.IdTokenType {
	value := new(types.IdTokenType)
	value.IdToken = text
	value.Type = kind

	return value
}

// infoCall is one of the two operations that answer idTokenInfo.
type infoCall func(
	ctx context.Context, server *ocpp21.Server, presented *types.IdTokenType,
) (*types.IdTokenInfoType, error)

// infoCalls returns Authorize (use case C01) and TransactionEvent (use case
// E01).
func infoCalls() map[string]infoCall {
	return map[string]infoCall{
		"Authorize": func(
			ctx context.Context,
			server *ocpp21.Server,
			presented *types.IdTokenType,
		) (*types.IdTokenInfoType, error) {
			request := new(messages.AuthorizeRequest)
			request.IdToken = presented

			answer, err := server.Authorize(ctx, &apidecider.AuthorizeRequest{
				StationId: stationID, Request: request,
			})

			return answer.GetResponse().GetIdTokenInfo(), err
		},
		"TransactionEvent": func(
			ctx context.Context,
			server *ocpp21.Server,
			presented *types.IdTokenType,
		) (*types.IdTokenInfoType, error) {
			request := new(messages.TransactionEventRequest)
			request.IdToken = presented

			answer, err := server.TransactionEvent(
				ctx, &apidecider.TransactionEventRequest{
					StationId: stationID, Request: request,
				},
			)

			return answer.GetResponse().GetIdTokenInfo(), err
		},
	}
}

// The status is the one of the token table, an idToken is case insensitive
// (IdTokenType), an idToken that the table does not hold is Unknown, and one
// of type NoAuthorization is Accepted (C02.FR.02).
func TestIdTokenInfo(t *testing.T) {
	t.Parallel()

	server := newServer(t)

	for _, test := range []struct {
		presented *types.IdTokenType
		group     string
		want      types.AuthorizationStatusEnumType
	}{
		{idToken(acceptedToken, rfid), group, tokenAccepted},
		{idToken("accepted", rfid), group, tokenAccepted},
		{idToken(blockedToken, rfid), "", tokenBlocked},
		{idToken("EXPIRED", rfid), "", tokenExpired},
		{idToken("INVALID", rfid), "", tokenInvalid},
		{idToken("OTHER", rfid), "", tokenUnknown},
		{idToken("", none), "", tokenAccepted},
	} {
		for name, call := range infoCalls() {
			info, err := call(t.Context(), server, test.presented)
			if err != nil || info.GetStatus() != test.want ||
				info.GetGroupIdToken().GetIdToken() != test.group {
				t.Errorf("%s(%v) = %v, %v; want %v and group %q",
					name, test.presented, info, err, test.want, test.group)
			}
		}
	}
}

// A failing token table is Unavailable, so the engine sends its fallback (ADR
// 0017) and never a guessed status.
func TestIdTokenInfo_Errors(t *testing.T) {
	t.Parallel()

	for name, call := range infoCalls() {
		_, err := call(
			t.Context(), failingServer(), idToken(acceptedToken, rfid),
		)
		if status.Code(err) != codes.Unavailable {
			t.Errorf("%s on a failing store: error = %v; want Unavailable",
				name, err)
		}

		_, err = call(t.Context(), newServer(t), idToken("", rfid))
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s with an empty idToken: error = %v; "+
				"want InvalidArgument", name, err)
		}
	}
}

// A TransactionEvent without an idToken gets no idTokenInfo.
func TestTransactionEvent_WithoutIDToken(t *testing.T) {
	t.Parallel()

	answer, err := newServer(t).TransactionEvent(
		t.Context(), new(apidecider.TransactionEventRequest),
	)
	if err != nil || answer.GetResponse() == nil ||
		answer.GetResponse().GetIdTokenInfo() != nil {
		t.Errorf("TransactionEvent = %v, %v; want no idTokenInfo",
			answer, err)
	}
}

// The answer of a station that boots is the one the operator set, or Accepted
// (use cases B01 to B03).
func TestBootNotification(t *testing.T) {
	t.Parallel()

	const interval = 5

	boots := new(boot.MemoryStore)
	server := ocpp21.NewServer(
		decider.New(new(token.MemoryStore), boots), ocpp21.Services{},
	)
	request := new(apidecider.BootNotificationRequest)
	request.StationId = stationID

	for want, answer := range map[types.RegistrationStatusEnumType]boot.Answer{
		bootAccepted: boot.Default(),
		bootPending:  {Status: boot.StatusPending, Interval: interval},
		bootRejected: {Status: boot.StatusRejected, Interval: interval},
	} {
		_ = boots.Put(t.Context(), stationID, answer)

		got, err := server.BootNotification(t.Context(), request)
		if err != nil || got.GetStatus() != want ||
			got.GetInterval() != answer.Interval {
			t.Errorf("BootNotification = %v, %v; want %v", got, err, answer)
		}
	}

	_, err := failingServer().BootNotification(t.Context(), request)
	if status.Code(err) != codes.Unavailable {
		t.Errorf("BootNotification error = %v; want Unavailable", err)
	}
}

// knownCost is a Costs that knows one cost, or none when it is empty.
type knownCost string

func (c knownCost) TotalCost(
	_ context.Context, station string, _ *messages.TransactionEventRequest,
) (string, bool) {
	return string(c), c != "" && station == stationID
}

// An event gets the running cost (I02.FR.01) or the final cost (I03.FR.02) when
// it is known. The first event of a transaction gets none.
func TestTransactionEvent_TotalCost(t *testing.T) {
	t.Parallel()

	const (
		started = types.
			TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_STARTED
		ended = types.
			TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_ENDED
		updated = types.
			TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_UPDATED
		total = "1.25"
	)

	dec := decider.New(new(token.MemoryStore), new(boot.MemoryStore))

	for _, test := range []struct {
		costs     ocpp21.Costs
		want      string
		eventType types.TransactionEventEnumType
	}{
		{knownCost(total), total, ended},
		{knownCost(total), total, updated},
		{knownCost(total), "", started},
		{knownCost(""), "", ended},
		{nil, "", ended},
	} {
		request := new(messages.TransactionEventRequest)
		request.EventType = test.eventType

		services := ocpp21.Services{Costs: test.costs}
		answer, err := ocpp21.NewServer(dec, services).
			TransactionEvent(
				t.Context(), &apidecider.TransactionEventRequest{
					StationId: stationID, Request: request,
				},
			)

		got := answer.GetResponse()
		if err != nil || got.GetTotalCost() != test.want ||
			(got.TotalCost != nil) != (test.want != "") {
			t.Errorf("%v with %v: %v, %v; want totalCost %q",
				test.eventType, test.costs, got, err, test.want)
		}
	}
}

// signer is a Signer that accepts one csr, from a request with a requestId.
type signer string

func (s signer) SignRequest(
	_ context.Context, station, csr string, requestID *int32,
) error {
	if station != stationID || csr != string(s) || requestID == nil {
		return errStore
	}

	return nil
}

// A SignCertificateRequest that the signer accepts is Accepted (A02.FR.11). Any
// other one is Rejected (A02.FR.12). A V2GCertificate and a V2G20Certificate
// have a signer of their own.
func TestSignCertificate(t *testing.T) {
	t.Parallel()

	const (
		forStation = types.
				CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_CHARGING_STATION_CERTIFICATE
		forV2G = types.
			CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_V2_G_CERTIFICATE
		forV2G20 = types.
				CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_V2_G20_CERTIFICATE
		omitted  = types.CertificateSigningUseEnumType(0)
		accepted = types.
				GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_ACCEPTED
		rejected = types.
				GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED
		good  = "good"
		v2g   = "v2g"
		v2g20 = "v2g20"
	)

	server := ocpp21.NewServer(
		decider.New(new(token.MemoryStore), new(boot.MemoryStore)),
		ocpp21.Services{
			Signer: signer(good), V2GSigner: signer(v2g),
			V2G20Signer: signer(v2g20),
		},
	)

	for _, test := range []struct {
		csr  string
		use  types.CertificateSigningUseEnumType
		want types.GenericStatusEnumType
	}{
		{good, forStation, accepted},
		{good, omitted, accepted},
		{good, forV2G, rejected},
		{v2g, forV2G, accepted},
		{v2g, forV2G20, rejected},
		{v2g20, forV2G20, accepted},
		{"bad", forStation, rejected},
	} {
		request := new(messages.SignCertificateRequest)
		request.Csr = test.csr
		request.CertificateType = test.use
		request.RequestId = new(int32)

		answer, err := server.SignCertificate(
			t.Context(), &apidecider.SignCertificateRequest{
				StationId: stationID, Request: request,
			},
		)
		if err != nil || answer.GetResponse().GetStatus() != test.want {
			t.Errorf("SignCertificate(%q, %v) = %v, %v; want %v",
				test.csr, test.use, answer, err, test.want)
		}
	}
}

// With no implementation for the vendorId the answer is UnknownVendorId
// (P02.FR.06), and with no Certificate Authority a SignCertificateRequest is
// Rejected (A02.FR.12).
func TestRefusals(t *testing.T) {
	t.Parallel()

	const rejected = types.
		GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED

	server := newServer(t)

	data, err := server.DataTransfer(
		t.Context(), new(apidecider.DataTransferRequest),
	)
	if err != nil || data.GetResponse().GetStatus() != unknownVendorID {
		t.Errorf("DataTransfer = %v, %v; want UnknownVendorId", data, err)
	}

	sign, err := server.SignCertificate(
		t.Context(), new(apidecider.SignCertificateRequest),
	)
	if err != nil || sign.GetResponse().GetStatus() != rejected {
		t.Errorf("SignCertificate = %v, %v; want Rejected", sign, err)
	}
}
