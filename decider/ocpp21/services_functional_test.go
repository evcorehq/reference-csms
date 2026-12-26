//go:build !unit && !integration

package ocpp21_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	apidecider "github.com/evcorehq/ocppapi/ocpp21/decider"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/charging"
	"github.com/evcorehq/reference-csms/contract"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/decider/ocpp21"
	"github.com/evcorehq/reference-csms/token"
)

const (
	prepaid   = "PREPAID"
	empty     = "EMPTY"
	contrID   = "NL-ABC-C00000001-X"
	pspRef    = "PSP-1"
	finalCost = "1.50"
	chain     = "PEM"
	receipt   = "https://example.com/receipts/PSP-1"
	tariff    = `{"tariffId":"T1","currency":"EUR","energy":{"prices":[]}}`

	dynamicID = 7
)

const (
	genericAccepted = types.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_ACCEPTED
	genericRejected = types.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED

	eventStarted = types.TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_STARTED
	eventEnded   = types.TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_ENDED

	noCredit = types.AuthorizationStatusEnumType_AUTHORIZATION_STATUS_ENUM_TYPE_NO_CREDIT
	acBPT    = types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_AC_BPT
)

// services is a fake of the ports of the Server.
type services struct {
	certificateErr error
	driver         *charging.Driver
	limit          *types.TransactionLimitType
	chain          string
	contract       string
	settled        string
	hashes         int
	isKnown        bool
}

func (s *services) Event(
	_ string, _ *messages.TransactionEventRequest, driver *charging.Driver,
) (*types.TransactionLimitType, bool) {
	s.driver = driver

	return s.limit, s.limit != nil && s.limit.MaxCost != nil
}

func (*services) Needs(
	string, *messages.NotifyEVChargingNeedsRequest,
) types.NotifyEVChargingNeedsStatusEnumType {
	return types.NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_PROCESSING
}

func (s *services) Schedule(
	string, *messages.NotifyEVChargingScheduleRequest,
) bool {
	return s.isKnown
}

func (*services) Dynamic(
	_ string, profileID int32,
) (*types.ChargingScheduleUpdateType, bool) {
	limit := "16"

	return &types.ChargingScheduleUpdateType{Limit: &limit},
		profileID == dynamicID
}

func (s *services) End(_ *messages.TransactionEventRequest, total string) {
	s.settled = total
}

func (s *services) Notify(*messages.NotifySettlementRequest) bool {
	return s.isKnown
}

func (*services) ReceiptURL(string) string { return receipt }

func (s *services) CheckHashes(
	_ context.Context, hashes []*types.OCSPRequestDataType,
) error {
	s.hashes = len(hashes)

	return s.certificateErr
}

func (s *services) CheckChain(_ context.Context, chain, emaid string) error {
	s.chain, s.contract = chain, emaid

	return s.certificateErr
}

func (s *services) Status(
	context.Context, *types.OCSPRequestDataType,
) (string, error) {
	return "AAAA", s.certificateErr
}

func (*services) Next(
	_ context.Context, _ string, request *messages.Get15118EVCertificateRequest,
) (string, *int32, error) {
	if request.GetExiRequest() == notEXI {
		return "", nil, errNoContract
	}

	remaining := int32(1)

	return "exi", &remaining, nil
}

func (*services) TotalCost(
	context.Context, string, *messages.TransactionEventRequest,
) (string, bool) {
	return finalCost, true
}

// serverOf returns a Server that uses fake for each port, on a table with a
// token of a driver with an account, one without money, and a contract.
func serverOf(t *testing.T, fake *services) *ocpp21.Server {
	t.Helper()

	var tokens token.MemoryStore

	for _, row := range []token.Token{
		{ID: prepaid, Status: token.StatusAccepted, Account: token.Account{
			Balance: "20", Tariff: tariff, EnergyTransfer: "AC_BPT",
		}},
		{ID: empty, Status: token.StatusAccepted, Account: token.Account{
			Balance: "0.00", Tariff: tariff,
		}},
		{ID: contrID, Status: token.StatusAccepted},
		{ID: blockedToken, Status: token.StatusBlocked},
		{ID: "BROKEN", Status: token.StatusAccepted, Account: token.Account{
			Tariff: "{",
		}},
	} {
		err := tokens.Put(t.Context(), row)
		if err != nil {
			t.Fatal(err)
		}
	}

	return ocpp21.NewServer(
		decider.New(&tokens, new(boot.MemoryStore)),
		ocpp21.Services{
			Costs: fake, Sessions: fake, Payments: fake,
			Certificates: fake, Contracts: fake,
		},
	)
}

func authorize(
	t *testing.T, server *ocpp21.Server, request *messages.AuthorizeRequest,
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

// The answer has the tariff of the driver (I08.FR.01) and the energy transfers
// (Q01.FR.01). A prepaid card is not for the cache of the station (C17.FR.01),
// and without money it is NoCredit (C17.FR.02).
func TestAuthorize_Account(t *testing.T) {
	t.Parallel()

	server := serverOf(t, new(services))

	got := authorize(t, server, &messages.AuthorizeRequest{
		IdToken: idToken(prepaid, rfid),
	})
	if got.GetIdTokenInfo().GetStatus() != tokenAccepted ||
		got.GetIdTokenInfo().GetCacheExpiryDateTime().GetSeconds() == 0 ||
		got.GetIdTokenInfo().GetCacheExpiryDateTime().GetNanos() != 0 ||
		got.GetTariff().GetTariffId() != "T1" ||
		len(got.GetAllowedEnergyTransfer()) != 1 ||
		got.GetAllowedEnergyTransfer()[0] != acBPT {
		t.Errorf("answer = %v", got)
	}

	got = authorize(t, server, &messages.AuthorizeRequest{
		IdToken: idToken(empty, rfid),
	})
	if got.GetIdTokenInfo().GetStatus() != noCredit ||
		got.GetTariff() != nil {
		t.Errorf("answer = %v; want NoCredit without a tariff", got)
	}

	_, err := server.Authorize(t.Context(), &apidecider.AuthorizeRequest{
		Request: &messages.AuthorizeRequest{IdToken: idToken("BROKEN", rfid)},
	})
	if err == nil {
		t.Error("an account that cannot be read gets an answer")
	}
}

// withChain returns a request with a chain of certificates.
func withChain(tokenID, kind string) *messages.AuthorizeRequest {
	pem := chain

	return &messages.AuthorizeRequest{
		IdToken: idToken(tokenID, kind), Certificate: &pem,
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
		"good":       {nil, contrID, types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_ACCEPTED, tokenAccepted},
		"expired":    {contract.ErrExpired, contrID, types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CERTIFICATE_EXPIRED, tokenExpired},
		"revoked":    {contract.ErrRevoked, contrID, types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CERTIFICATE_REVOKED, tokenInvalid},
		"unverified": {contract.ErrUnverified, contrID, types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CERT_CHAIN_ERROR, tokenInvalid},
		"cancelled":  {nil, blockedToken, types.AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CONTRACT_CANCELLED, tokenBlocked},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := &services{certificateErr: test.err}
			got := authorize(
				t, serverOf(t, fake), withChain(test.tokenID, "eMAID"),
			)

			if got.GetCertificateStatus() != test.certificate ||
				got.GetIdTokenInfo().GetStatus() != test.status ||
				fake.chain != chain || fake.contract != test.tokenID {
				t.Errorf("answer = %v; want %v, %v",
					got, test.certificate, test.status)
			}
		})
	}
}

// The hash data comes before the chain, and only an eMAID names a contract.
func TestAuthorize_HashData(t *testing.T) {
	t.Parallel()

	fake := new(services)
	request := withChain(prepaid, rfid)
	_ = authorize(t, serverOf(t, fake), request)

	if fake.contract != "" {
		t.Errorf("contract = %q; want none", fake.contract)
	}

	request.Iso15118CertificateHashData = []*types.OCSPRequestDataType{{}}
	fake = new(services)
	_ = authorize(t, serverOf(t, fake), request)

	if fake.hashes != 1 || fake.chain != "" {
		t.Errorf("hashes = %d, chain %q; want only the hash data",
			fake.hashes, fake.chain)
	}
}

func sendEvent(
	t *testing.T,
	server *ocpp21.Server,
	kind types.TransactionEventEnumType,
	presented *types.IdTokenType,
) *messages.TransactionEventResponse {
	t.Helper()

	answer, err := server.TransactionEvent(
		t.Context(), &apidecider.TransactionEventRequest{
			StationId: stationID,
			Request: &messages.TransactionEventRequest{
				EventType: kind, IdToken: presented,
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	return answer.GetResponse()
}

// A transaction with a limit in cost gets its cost in the first response
// (E16.FR.11). One with another limit does not.
func TestTransactionEvent_Limit(t *testing.T) {
	t.Parallel()

	ten := "10"
	fake := &services{limit: &types.TransactionLimitType{MaxCost: &ten}}
	server := serverOf(t, fake)

	got := sendEvent(t, server, eventStarted, idToken(prepaid, rfid))
	if got.GetTransactionLimit().GetMaxCost() != ten ||
		got.GetTotalCost() != "0.00" ||
		fake.driver == nil || fake.driver.Balance != "20" {
		t.Errorf("answer = %v, driver %v", got, fake.driver)
	}

	got = sendEvent(t, server, eventEnded, nil)
	if got.GetTotalCost() != finalCost || fake.driver != nil ||
		fake.settled != "" {
		t.Errorf("answer = %v; want the cost 1.50 and no payment", got)
	}

	fake.limit = &types.TransactionLimitType{MaxEnergy: &ten}

	got = sendEvent(t, server, eventStarted, idToken(blockedToken, rfid))
	if got.TotalCost != nil || fake.driver != nil {
		t.Errorf("answer = %v, driver %v; want no cost, no driver",
			got, fake.driver)
	}
}

// The end of a DirectPayment settles the payment (C21.FR.05).
func TestTransactionEvent_Payment(t *testing.T) {
	t.Parallel()

	fake := new(services)

	got := sendEvent(
		t, serverOf(t, fake), eventEnded, idToken(pspRef, "DirectPayment"),
	)
	if got.GetIdTokenInfo().GetStatus() != tokenAccepted ||
		fake.settled != finalCost {
		t.Errorf("answer = %v, settled %q", got, fake.settled)
	}
}

// answers holds the status in the answer to each of the other requests, and
// what comes with it.
type answers struct {
	needs, schedule, pull, certificate, contract, settlement string
}

// ask sends each of the other requests.
func ask(t *testing.T, server *ocpp21.Server) answers {
	t.Helper()

	ctx := t.Context()
	needs, _ := server.NotifyEVChargingNeeds(
		ctx, new(apidecider.NotifyEVChargingNeedsRequest),
	)
	schedule, _ := server.NotifyEVChargingSchedule(
		ctx, new(apidecider.NotifyEVChargingScheduleRequest),
	)
	pull, _ := server.PullDynamicScheduleUpdate(
		ctx, &apidecider.PullDynamicScheduleUpdateRequest{
			Request: &messages.PullDynamicScheduleUpdateRequest{
				ChargingProfileId: dynamicID,
			},
		},
	)
	certificate, _ := server.GetCertificateStatus(
		ctx, new(apidecider.GetCertificateStatusRequest),
	)
	exi, _ := server.Get15118EVCertificate(
		ctx, new(apidecider.Get15118EVCertificateRequest),
	)
	settlement, _ := server.NotifySettlement(
		ctx, new(apidecider.NotifySettlementRequest),
	)

	return answers{
		needs:    word(needs.GetResponse().GetStatus()),
		schedule: word(schedule.GetResponse().GetStatus()),
		pull: word(pull.GetResponse().GetStatus()) +
			pull.GetResponse().GetScheduleUpdate().GetLimit(),
		certificate: word(certificate.GetResponse().GetStatus()) +
			certificate.GetResponse().GetOcspResult(),
		contract: word(exi.GetResponse().GetStatus()) +
			exi.GetResponse().GetExiResponse(),
		settlement: settlement.GetResponse().GetReceiptUrl(),
	}
}

// word returns the last word of the name of a status, with a space.
func word(status fmt.Stringer) string {
	name := status.String()

	return name[strings.LastIndex(name, "_")+1:] + " "
}

// Each answer comes from its service. Without a service the Server refuses,
// except for a schedule: the CSMS then has no profile that it can exceed.
func TestServices(t *testing.T) {
	t.Parallel()

	got := ask(t, serverOf(t, &services{isKnown: true}))

	want := answers{
		needs: "PROCESSING ", schedule: "ACCEPTED ", pull: "ACCEPTED 16",
		certificate: "ACCEPTED AAAA", contract: "ACCEPTED exi",
		settlement: receipt,
	}
	if got != want {
		t.Errorf("with services = %+v; want %+v", got, want)
	}

	got = ask(t, newServer(t))

	want = answers{
		needs: "REJECTED ", schedule: "ACCEPTED ", pull: "REJECTED ",
		certificate: failed, contract: failed, settlement: "",
	}
	if got != want {
		t.Errorf("without services = %+v; want %+v", got, want)
	}
}

// Without a checker no contract certificate is verified, and a failing
// responder gives no OCSP response (M06.FR.04).
func TestCertificates_Failures(t *testing.T) {
	t.Parallel()

	got := authorize(t, newServer(t), withChain(acceptedToken, rfid))
	if got.GetIdTokenInfo().GetStatus() != tokenInvalid {
		t.Errorf("answer = %v; want Invalid", got)
	}

	server := serverOf(t, &services{certificateErr: contract.ErrUnverified})

	answer, err := server.GetCertificateStatus(
		t.Context(), new(apidecider.GetCertificateStatusRequest),
	)
	if err != nil || answer.GetResponse().OcspResult != nil {
		t.Errorf("answer = %v, %v; want no result", answer, err)
	}
}

// The CSMS takes each stream (N11.FR.03) and checks a VAT number (C18.FR.09).
func TestStreamAndVAT(t *testing.T) {
	t.Parallel()

	server := newServer(t)

	stream, err := server.OpenPeriodicEventStream(
		t.Context(), new(apidecider.OpenPeriodicEventStreamRequest),
	)
	if err != nil || stream.GetResponse().GetStatus() != genericAccepted {
		t.Errorf("stream = %v, %v; want Accepted", stream, err)
	}

	evse := int32(2)

	for number, want := range map[string]types.GenericStatusEnumType{
		"NL123456789B01": genericAccepted, "123": genericRejected,
	} {
		answer, vatErr := server.VatNumberValidation(
			t.Context(), &apidecider.VatNumberValidationRequest{
				Request: &messages.VatNumberValidationRequest{
					VatNumber: number, EvseId: &evse,
				},
			},
		)

		response := answer.GetResponse()
		if vatErr != nil || response.GetStatus() != want ||
			response.GetVatNumber() != number ||
			response.GetEvseId() != evse {
			t.Errorf("VAT = %v, %v; want %v", answer, vatErr, want)
		}
	}
}

// notEXI is a request of an EV that the provider does not take.
const notEXI = "text"

// failed is the status of an answer without a certificate.
const failed = "FAILED "

var errNoContract = errors.New("no contract")

// Without a contract the answer is Failed (M01 and M02).
func TestGet15118EVCertificateFailed(t *testing.T) {
	t.Parallel()

	answer, err := serverOf(t, new(services)).Get15118EVCertificate(
		t.Context(), &apidecider.Get15118EVCertificateRequest{
			Request: &messages.Get15118EVCertificateRequest{
				ExiRequest: notEXI,
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if got := word(answer.GetResponse().GetStatus()); got != failed ||
		answer.GetResponse().GetExiResponse() != "" {
		t.Errorf("answer = %v; want Failed", answer.GetResponse())
	}
}
