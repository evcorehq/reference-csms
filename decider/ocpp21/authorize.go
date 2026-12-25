package ocpp21

import (
	"context"
	"errors"
	"math/big"
	"time"

	apidecider "github.com/evcorehq/ocppapi/ocpp21/decider"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/charging"
	"github.com/evcorehq/reference-csms/contract"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/internal/accounts"
	"github.com/evcorehq/reference-csms/payment"
	"github.com/evcorehq/reference-csms/token"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// emaid is the type of an idToken that is the id of a contract.
const emaid = "eMAID"

// The answers for a contract certificate.
//
//nolint:revive // the generated names are long
const (
	certificateAccepted = types.
				AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_ACCEPTED
	certificateExpired = types.
				AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CERTIFICATE_EXPIRED
	certificateRevoked = types.
				AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CERTIFICATE_REVOKED
	certificateUnverified = types.
				AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CERT_CHAIN_ERROR
	contractCancelled = types.
				AuthorizeCertificateStatusEnumType_AUTHORIZE_CERTIFICATE_STATUS_ENUM_TYPE_CONTRACT_CANCELLED
)

// started and ended are the eventTypes of the first and the last event of a
// transaction.
const (
	started = types.
		TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_STARTED
	ended = types.
		TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_ENDED
)

// noCost is the cost of a transaction that starts.
const noCost = "0.00"

// Authorize answers the idTokenInfo of the idToken (C01.FR.02), the
// certificateStatus of its contract certificate (C07), and the tariff and the
// energy transfers of the driver (I08.FR.01 and Q01.FR.01).
func (s *Server) Authorize(
	ctx context.Context,
	request *apidecider.AuthorizeRequest,
) (*apidecider.AuthorizeResponse, error) {
	authorize := request.GetRequest()

	info, driver, err := s.idTokenInfo(ctx, authorize.GetIdToken())
	if err != nil {
		return nil, err
	}

	answer := new(messages.AuthorizeResponse)
	answer.IdTokenInfo = info

	if authorize.Certificate != nil ||
		authorize.GetIso15118CertificateHashData() != nil {
		answer.CertificateStatus = s.checkContract(ctx, authorize, info)
	}

	if info.GetStatus() == tokenAccepted {
		answer.Tariff = driver.Tariff
		answer.AllowedEnergyTransfer = driver.Modes
	}

	return &apidecider.AuthorizeResponse{Response: answer}, nil
}

// checkContract returns the certificateStatus of a contract certificate, and
// changes the status in info when the certificate is not valid (C07.FR.13 to
// C07.FR.17).
func (s *Server) checkContract(
	ctx context.Context,
	request *messages.AuthorizeRequest,
	info *types.IdTokenInfoType,
) types.AuthorizeCertificateStatusEnumType {
	err := s.checkCertificates(ctx, request)

	switch {
	case errors.Is(err, contract.ErrExpired):
		info.Status = tokenExpired

		return certificateExpired
	case errors.Is(err, contract.ErrRevoked):
		info.Status = tokenInvalid

		return certificateRevoked
	case err != nil:
		info.Status = tokenInvalid

		return certificateUnverified
	}

	//nolint:exhaustive // with any other status the contract is good
	switch info.GetStatus() {
	case tokenBlocked, tokenExpired, tokenInvalid, tokenUnknown:
		return contractCancelled
	default:
		return certificateAccepted
	}
}

// checkCertificates checks the hash data, or else the chain. A station that
// could verify the chain sends the hash data.
func (s *Server) checkCertificates(
	ctx context.Context,
	request *messages.AuthorizeRequest,
) error {
	if s.services.Certificates == nil {
		return contract.ErrUnverified
	}

	if hashes := request.GetIso15118CertificateHashData(); hashes != nil {
		//nolint:wrapcheck // the caller compares it
		return s.services.Certificates.CheckHashes(ctx, hashes)
	}

	contractID := ""
	if request.GetIdToken().GetType() == emaid {
		contractID = request.GetIdToken().GetIdToken()
	}

	//nolint:wrapcheck // the caller compares it
	return s.services.Certificates.CheckChain(
		ctx, request.GetCertificate(), contractID,
	)
}

// TransactionEvent answers the idTokenInfo of the idToken, when the event has
// one (E01.FR.12), the transactionLimit when the CSMS sets or changes it
// (E16.FR.02), and the totalCost when it is known: the running cost when the
// eventType is Updated (I02.FR.01), the final cost when it is Ended
// (I03.FR.02). A transaction with a limit in cost gets the cost in the first
// response too (E16.FR.11).
func (s *Server) TransactionEvent(
	ctx context.Context,
	request *apidecider.TransactionEventRequest,
) (*apidecider.TransactionEventResponse, error) {
	event := request.GetRequest()
	answer := new(messages.TransactionEventResponse)

	var driver *charging.Driver

	if idToken := event.GetIdToken(); idToken != nil {
		info, account, err := s.idTokenInfo(ctx, idToken)
		if err != nil {
			return nil, err
		}

		answer.IdTokenInfo = info
		driver = account.acceptedDriver(info)
	}

	isCostLimited := false

	if s.services.Sessions != nil {
		answer.TransactionLimit, isCostLimited = s.services.Sessions.Event(
			request.GetStationId(), event, driver,
		)
	}

	if isCostLimited || event.GetEventType() != started {
		answer.TotalCost = s.totalCost(ctx, request.GetStationId(), event)
	}

	s.settle(event, answer.GetTotalCost())

	return &apidecider.TransactionEventResponse{Response: answer}, nil
}

// settle settles the payment of a DirectPayment that ended.
func (s *Server) settle(
	event *messages.TransactionEventRequest, totalCost string,
) {
	if s.services.Payments != nil && event.GetEventType() == ended &&
		event.GetIdToken().GetType() == payment.DirectPayment {
		s.services.Payments.End(event, totalCost)
	}
}

// totalCost returns the cost of the transaction up to event, or nil when it is
// not known.
func (s *Server) totalCost(
	ctx context.Context,
	stationID string,
	event *messages.TransactionEventRequest,
) *string {
	if s.services.Costs == nil {
		return nil
	}

	if event.GetEventType() == started {
		total := noCost

		return &total
	}

	total, isKnown := s.services.Costs.TotalCost(ctx, stationID, event)
	if !isKnown {
		return nil
	}

	return &total
}

// account is what the token table says about the driver.
type account struct {
	charging.Driver

	// Tariff is the tariff of the driver, or nil.
	Tariff *types.TariffType
}

// acceptedDriver returns the driver when info accepts the idToken, or nil.
func (a account) acceptedDriver(
	info *types.IdTokenInfoType,
) *charging.Driver {
	if info.GetStatus() != tokenAccepted {
		return nil
	}

	return &a.Driver
}

// noAccount returns the account of an idToken that the CSMS knows nothing
// about.
func noAccount() account {
	return account{
		Driver: charging.Driver{Balance: "", Modes: nil}, Tariff: nil,
	}
}

// idTokenInfo returns the idTokenInfo of idToken from the token table. A store
// failure is the gRPC error Unavailable, and an idToken that is no token id is
// InvalidArgument.
func (s *Server) idTokenInfo(
	ctx context.Context,
	idToken *types.IdTokenType,
) (*types.IdTokenInfoType, account, error) {
	info := new(types.IdTokenInfoType)

	// The payment service provider authorized a DirectPayment (C18.FR.05).
	if idToken.GetType() == noAuthorization ||
		idToken.GetType() == payment.DirectPayment {
		info.Status = tokenAccepted

		return info, noAccount(), nil
	}

	tokenID, err := token.NewID(idToken.GetIdToken())
	if err != nil {
		return nil, noAccount(), status.Error(
			codes.InvalidArgument, msgBadIDToken,
		)
	}

	found, err := s.decider.Authorize(ctx, tokenID)

	switch {
	case err == nil:
	case errors.Is(err, decider.ErrUnknownToken):
		info.Status = tokenUnknown

		return info, noAccount(), nil
	default:
		return nil, noAccount(), status.Error(
			codes.Unavailable, msgStoreFailed,
		)
	}

	info.Status = authorizationStatus(found.Status)
	info.GroupIdToken = groupIDToken(found.GroupID)
	setCredit(info, found.Account.Balance)

	// The token API stores only an account that it can read.
	driver, err := accounts.Read(found.Account)
	if err != nil {
		return nil, noAccount(), status.Error(
			codes.Unavailable, msgStoreFailed,
		)
	}

	return info, account{
		Driver: charging.Driver{
			Balance: found.Account.Balance, Modes: driver.Modes,
		},
		Tariff: driver.Tariff,
	}, nil
}

// positive is the result of Sign for an amount above zero.
const positive = 1

// setCredit changes info for a prepaid card: it is not for the authorization
// cache of the station, and without money it is NoCredit (C17.FR.01 and
// C17.FR.02).
func setCredit(info *types.IdTokenInfoType, balance string) {
	money, isNumber := new(big.Rat).SetString(balance)
	if !isNumber {
		return
	}

	info.CacheExpiryDateTime = timestamppb.New(time.Now().Truncate(time.Second))

	if info.GetStatus() == tokenAccepted && money.Sign() != positive {
		info.Status = tokenNoCredit
	}
}
