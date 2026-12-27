//go:build !unit && !integration

package ocpp201_test

import (
	"context"
	"errors"
	"testing"

	apidecider "github.com/evcorehq/ocppapi/ocpp201/decider"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	messages21 "github.com/evcorehq/ocppapi/ocpp21/messages"
	types21 "github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/contract"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/decider/ocpp201"
	"github.com/evcorehq/reference-csms/token"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	chain        = "CHAIN"
	contractID   = "NLEVCC00001234"
	blockedID    = "NLEVCC00005678"
	responder    = "http://ocsp.example"
	exiResponse  = "exi"
	ocspResponse = "AAAA"
	scheduleID   = 3
	evseID       = 2

	emaid = types.IdTokenEnumType_ID_TOKEN_ENUM_TYPE_E_MAID
)

// services is each service of the Server. It keeps what the Server asks.
type services struct {
	// err is the answer about a certificate or a contract.
	err      error
	chain    string
	contract string
	hashes   []*types21.OCSPRequestDataType
	events   []*messages21.TransactionEventRequest
	// selected is the schedule that the EV selected.
	selected int32
	// isGood is the answer about the needs and the schedule of an EV.
	isGood bool
}

func (s *services) Event201(
	_ string, event *messages21.TransactionEventRequest,
) {
	s.events = append(s.events, event)
}

func (s *services) Needs(
	string, *messages21.NotifyEVChargingNeedsRequest,
) types21.NotifyEVChargingNeedsStatusEnumType {
	if s.isGood {
		return types21.NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_ACCEPTED
	}

	return types21.NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_REJECTED
}

func (s *services) Schedule(
	_ string, request *messages21.NotifyEVChargingScheduleRequest,
) bool {
	s.selected = request.GetSelectedChargingScheduleId()

	return s.isGood
}

func (s *services) CheckHashes(
	_ context.Context, hashes []*types21.OCSPRequestDataType,
) error {
	s.hashes = hashes

	return s.err
}

func (s *services) CheckChain(_ context.Context, chain, emaid string) error {
	s.chain, s.contract = chain, emaid

	return s.err
}

func (s *services) Status(
	context.Context, *types21.OCSPRequestDataType,
) (string, error) {
	return ocspResponse, s.err
}

func (s *services) Next(
	context.Context, string, *messages21.Get15118EVCertificateRequest,
) (string, *int32, error) {
	return exiResponse, nil, s.err
}

// serverOf returns a Server that uses fake for each port, on a table with two
// contracts.
func serverOf(t *testing.T, fake *services) *ocpp201.Server {
	t.Helper()

	var tokens token.MemoryStore

	for _, row := range []token.Token{
		tokenOf(contractID, token.StatusAccepted, ""),
		tokenOf(blockedID, token.StatusBlocked, ""),
	} {
		err := tokens.Put(t.Context(), row)
		if err != nil {
			t.Fatal(err)
		}
	}

	return ocpp201.NewServer(
		decider.New(&tokens, new(boot.MemoryStore)),
		ocpp201.Services{
			Sessions: fake, Certificates: fake, Contracts: fake,
		},
	)
}

func authorize(
	t *testing.T, server *ocpp201.Server, request *messages.AuthorizeRequest,
) *messages.AuthorizeResponse {
	t.Helper()

	answer, err := server.Authorize(t.Context(), &apidecider.AuthorizeRequest{
		StationId: stationID, Request: request,
	})
	if err != nil {
		t.Fatal(err)
	}

	return answer.GetResponse()
}

// withChain returns a request with a chain of certificates.
func withChain(tokenID string) *messages.AuthorizeRequest {
	pem := chain

	return &messages.AuthorizeRequest{
		IdToken: idToken(tokenID, emaid), Certificate: &pem,
	}
}

// unknownValue is a number that no enumeration has.
const unknownValue = 99

// badData returns hash data that breaks a rule of the spec.
func badData() *types.OCSPRequestDataType {
	return &types.OCSPRequestDataType{HashAlgorithm: unknownValue}
}

func ocspData() *types.OCSPRequestDataType {
	return &types.OCSPRequestDataType{
		HashAlgorithm: types.HashAlgorithmEnumType_HASH_ALGORITHM_ENUM_TYPE_SHA256,
		ResponderUrl:  responder,
	}
}

// The certificateStatus and the status follow C07.FR.13 to C07.FR.17.
func TestAuthorize_Contract(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		err         error
		tokenID     string
		certificate types.AuthorizeCertificateStatusEnumType
		status      types.AuthorizationStatusEnumType
	}{
		"good":       {nil, contractID, types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_ACCEPTED, tokenAccepted},
		"expired":    {contract.ErrExpired, contractID, types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CERTIFICATE_EXPIRED, tokenExpired},
		"revoked":    {contract.ErrRevoked, contractID, types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CERTIFICATE_REVOKED, tokenInvalid},
		"unverified": {contract.ErrUnverified, contractID, types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CERT_CHAIN_ERROR, tokenInvalid},
		"cancelled":  {nil, blockedID, types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CONTRACT_CANCELLED, tokenBlocked},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := &services{err: test.err}
			got := authorize(t, serverOf(t, fake), withChain(test.tokenID))

			if got.GetCertificateStatus() != test.certificate ||
				got.GetIdTokenInfo().GetStatus() != test.status ||
				fake.chain != chain || fake.contract != test.tokenID {
				t.Errorf("answer = %v; want %v, %v",
					got, test.certificate, test.status)
			}
		})
	}
}

// The hash data comes before the chain. Hash data that breaks a rule, and any
// certificate without a checker, is not verified.
func TestAuthorize_HashData(t *testing.T) {
	t.Parallel()

	const unverified = types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CERT_CHAIN_ERROR

	fake := new(services)
	request := withChain(contractID)
	request.Iso15118CertificateHashData = []*types.OCSPRequestDataType{
		ocspData(), ocspData(),
	}
	_ = authorize(t, serverOf(t, fake), request)

	if len(fake.hashes) != 2 || fake.chain != "" ||
		fake.hashes[1].GetResponderUrl() != responder {
		t.Errorf("hashes = %v, chain %q; want only the hash data",
			fake.hashes, fake.chain)
	}

	got := authorize(t, newServer(t), request)
	if got.GetCertificateStatus() != unverified {
		t.Errorf("without a checker: %v; want CertChainError", got)
	}

	request.Iso15118CertificateHashData = []*types.OCSPRequestDataType{
		badData(),
	}

	got = authorize(t, serverOf(t, new(services)), request)
	if got.GetCertificateStatus() != unverified {
		t.Errorf("with an unknown hashAlgorithm: %v; want CertChainError", got)
	}
}

// The running transactions learn each event.
func TestTransactionEvent_Sessions(t *testing.T) {
	t.Parallel()

	fake := new(services)

	_, err := serverOf(t, fake).TransactionEvent(
		t.Context(), &apidecider.TransactionEventRequest{
			StationId: stationID,
			Request: &messages.TransactionEventRequest{
				EventType:       types.TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_STARTED,
				TriggerReason:   types.TriggerReasonEnumType_TRIGGER_REASON_ENUM_TYPE_AUTHORIZED,
				TransactionInfo: &types.TransactionType{TransactionId: "TX-1"},
				IdToken:         idToken(contractID, emaid),
				Evse:            &types.EVSEType{Id: evseID},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(fake.events) != 1 ||
		fake.events[0].GetTransactionInfo().GetTransactionId() != "TX-1" ||
		fake.events[0].GetIdToken().GetType() != "eMAID" ||
		fake.events[0].GetEvse().GetId() != evseID {
		t.Errorf("events = %v; want the event of the station", fake.events)
	}
}

// The requests of an EV with ISO 15118.
func evNeeds() *apidecider.NotifyEVChargingNeedsRequest {
	return &apidecider.NotifyEVChargingNeedsRequest{
		StationId: stationID,
		Request: &messages.NotifyEVChargingNeedsRequest{
			EvseId: evseID,
			ChargingNeeds: &types.ChargingNeedsType{
				RequestedEnergyTransfer: types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_DC,
			},
		},
	}
}

func evSchedule() *apidecider.NotifyEVChargingScheduleRequest {
	return &apidecider.NotifyEVChargingScheduleRequest{
		StationId: stationID,
		Request: &messages.NotifyEVChargingScheduleRequest{
			EvseId: evseID,
			ChargingSchedule: &types.ChargingScheduleType{
				Id:               scheduleID,
				ChargingRateUnit: types.ChargingRateUnitEnumType_CHARGING_RATE_UNIT_ENUM_TYPE_W,
				ChargingSchedulePeriod: []*types.ChargingSchedulePeriodType{
					{Limit: "6000"},
				},
			},
		},
	}
}

func forStatus(ocsp *types.OCSPRequestDataType,
) *apidecider.GetCertificateStatusRequest {
	return &apidecider.GetCertificateStatusRequest{
		StationId: stationID,
		Request: &messages.GetCertificateStatusRequest{
			OcspRequestData: ocsp,
		},
	}
}

func forContract(
	action types.CertificateActionEnumType,
) *apidecider.Get15118EVCertificateRequest {
	return &apidecider.Get15118EVCertificateRequest{
		StationId: stationID,
		Request: &messages.Get15118EVCertificateRequest{
			Action: action, ExiRequest: exiResponse,
		},
	}
}

const install = types.CertificateActionEnumType_CERTIFICATE_ACTION_ENUM_TYPE_INSTALL

// answers holds the answers to the requests of an EV.
type answers struct {
	needs                       types.NotifyEVChargingNeedsStatusEnumType
	schedule                    types.GenericStatusEnumType
	certificate                 types.GetCertificateStatusEnumType
	contract                    types.Iso15118EVCertificateStatusEnumType
	ocspResponse, contractBytes string
}

func ask(t *testing.T, server *ocpp201.Server) answers {
	t.Helper()

	needs, needsErr := server.NotifyEVChargingNeeds(t.Context(), evNeeds())
	schedule, scheduleErr := server.NotifyEVChargingSchedule(
		t.Context(), evSchedule(),
	)
	certificate, certificateErr := server.GetCertificateStatus(
		t.Context(), forStatus(ocspData()),
	)
	exi, exiErr := server.Get15118EVCertificate(
		t.Context(), forContract(install),
	)

	err := errors.Join(needsErr, scheduleErr, certificateErr, exiErr)
	if err != nil {
		t.Fatal(err)
	}

	return answers{
		needs:         needs.GetResponse().GetStatus(),
		schedule:      schedule.GetResponse().GetStatus(),
		certificate:   certificate.GetResponse().GetStatus(),
		contract:      exi.GetResponse().GetStatus(),
		ocspResponse:  certificate.GetResponse().GetOcspResult(),
		contractBytes: exi.GetResponse().GetExiResponse(),
	}
}

// Each answer comes from its service. Without a service, or with one that
// fails, the Server refuses. Only a schedule is good without a service: the
// CSMS then has no profile that it can exceed.
func TestServices(t *testing.T) {
	t.Parallel()

	const (
		needsAccepted    = types.NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_ACCEPTED
		needsRejected    = types.NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_REJECTED
		genericAccepted  = types.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_ACCEPTED
		genericRejected  = types.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED
		statusAccepted   = types.GetCertificateStatusEnumType_GET_CERTIFICATE_STATUS_ENUM_TYPE_ACCEPTED
		statusFailed     = types.GetCertificateStatusEnumType_GET_CERTIFICATE_STATUS_ENUM_TYPE_FAILED
		contractAccepted = types.Iso15118EVCertificateStatusEnumType_ISO15118EV_CERTIFICATE_STATUS_ENUM_TYPE_ACCEPTED
		contractFailed   = types.Iso15118EVCertificateStatusEnumType_ISO15118EV_CERTIFICATE_STATUS_ENUM_TYPE_FAILED
	)

	good := &services{isGood: true}
	got := ask(t, serverOf(t, good))

	want := answers{
		needsAccepted, genericAccepted, statusAccepted, contractAccepted,
		ocspResponse, exiResponse,
	}
	if got != want || good.selected != scheduleID {
		t.Errorf("answers = %+v, schedule %d; want %+v, %d",
			got, good.selected, want, scheduleID)
	}

	got = ask(t, serverOf(t, &services{err: contract.ErrUnverified}))

	want = answers{
		needsRejected, genericRejected, statusFailed, contractFailed, "", "",
	}
	if got != want {
		t.Errorf("answers = %+v; want %+v", got, want)
	}

	got = ask(t, newServer(t))

	want.schedule = genericAccepted
	if got != want {
		t.Errorf("without services = %+v; want %+v", got, want)
	}
}

// A message that breaks a rule of the spec gets no answer, so the engine sends
// its fallback (ADR 0017).
func TestServices_Invalid(t *testing.T) {
	t.Parallel()

	server := serverOf(t, new(services))
	schedule := evSchedule()
	schedule.Request.ChargingSchedule.ChargingRateUnit = unknownValue

	needs := evNeeds()
	needs.Request.ChargingNeeds.RequestedEnergyTransfer = unknownValue

	_, needsErr := server.NotifyEVChargingNeeds(t.Context(), needs)
	_, scheduleErr := server.NotifyEVChargingSchedule(t.Context(), schedule)
	_, statusErr := server.GetCertificateStatus(
		t.Context(), forStatus(badData()),
	)
	_, contractErr := server.Get15118EVCertificate(
		t.Context(), forContract(unknownValue),
	)
	_, eventErr := server.TransactionEvent(
		t.Context(), &apidecider.TransactionEventRequest{
			Request: &messages.TransactionEventRequest{EventType: unknownValue},
		},
	)

	for name, err := range map[string]error{
		"needs": needsErr, "schedule": scheduleErr, "status": statusErr,
		"contract": contractErr, "event": eventErr,
	} {
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: error = %v; want InvalidArgument", name, err)
		}
	}
}
