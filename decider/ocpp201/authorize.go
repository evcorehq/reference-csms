package ocpp201

import (
	"context"
	"errors"

	apidecider "github.com/evcorehq/ocppapi/ocpp201/decider"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	messages21 "github.com/evcorehq/ocppapi/ocpp21/messages"
	types21 "github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/contract"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/token"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// emaid is the type of an idToken that is the id of a contract.
const emaid = types.IdTokenEnumType_ID_TOKEN_ENUM_TYPE_E_MAID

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

// started is the eventType of the first event of a transaction.
const started = types.
	TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_STARTED

// Authorize answers the idTokenInfo of the idToken (C01.FR.02), and the
// certificateStatus of its contract certificate (C07).
func (s *Server) Authorize(
	ctx context.Context,
	request *apidecider.AuthorizeRequest,
) (*apidecider.AuthorizeResponse, error) {
	authorize := request.GetRequest()

	info, err := s.idTokenInfo(ctx, authorize.GetIdToken())
	if err != nil {
		return nil, err
	}

	answer := new(messages.AuthorizeResponse)
	answer.IdTokenInfo = info

	if authorize.Certificate != nil ||
		authorize.GetIso15118CertificateHashData() != nil {
		answer.CertificateStatus = s.checkContract(ctx, authorize, info)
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
		return s.checkHashes(ctx, hashes)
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

// checkHashes checks the hash data of the certificates.
func (s *Server) checkHashes(
	ctx context.Context,
	hashes []*types.OCSPRequestDataType,
) error {
	converted := make([]*types21.OCSPRequestDataType, len(hashes))

	for index, data := range hashes {
		converted[index] = new(types21.OCSPRequestDataType)

		err := convert(data, converted[index])
		if err != nil {
			return err
		}
	}

	//nolint:wrapcheck // the caller compares it
	return s.services.Certificates.CheckHashes(ctx, converted)
}

// TransactionEvent answers the idTokenInfo of the idToken, when the event has
// one (E01.FR.12), and the totalCost when it is known: the running cost when
// the eventType is Updated (I02.FR.01), the final cost when it is Ended
// (I03.FR.02).
func (s *Server) TransactionEvent(
	ctx context.Context,
	request *apidecider.TransactionEventRequest,
) (*apidecider.TransactionEventResponse, error) {
	event := request.GetRequest()
	answer := new(messages.TransactionEventResponse)

	err := s.recordEvent(request.GetStationId(), event)
	if err != nil {
		return nil, err
	}

	if idToken := event.GetIdToken(); idToken != nil {
		info, err := s.idTokenInfo(ctx, idToken)
		if err != nil {
			return nil, err
		}

		answer.IdTokenInfo = info
	}

	answer.TotalCost = s.totalCost(ctx, request.GetStationId(), event)

	return &apidecider.TransactionEventResponse{Response: answer}, nil
}

// recordEvent gives the event to the running transactions.
func (s *Server) recordEvent(
	stationID string,
	event *messages.TransactionEventRequest,
) error {
	if s.services.Sessions == nil {
		return nil
	}

	converted := new(messages21.TransactionEventRequest)

	err := convert(event, converted)
	if err != nil {
		return err
	}

	s.services.Sessions.Event201(stationID, converted)

	return nil
}

// totalCost returns the cost of the transaction up to event, or nil for the
// first event and when it is not known.
func (s *Server) totalCost(
	ctx context.Context,
	stationID string,
	event *messages.TransactionEventRequest,
) *string {
	if s.services.Costs == nil || event.GetEventType() == started {
		return nil
	}

	total, isKnown := s.services.Costs.TotalCost(ctx, stationID, event)
	if !isKnown {
		return nil
	}

	return &total
}

// idTokenInfo returns the idTokenInfo of idToken from the token table. A store
// failure is the gRPC error Unavailable, and an idToken that is no token id is
// InvalidArgument.
func (s *Server) idTokenInfo(
	ctx context.Context,
	idToken *types.IdTokenType,
) (*types.IdTokenInfoType, error) {
	info := new(types.IdTokenInfoType)

	if idToken.GetType() ==
		types.IdTokenEnumType_ID_TOKEN_ENUM_TYPE_NO_AUTHORIZATION {
		info.Status = tokenAccepted

		return info, nil
	}

	tokenID, err := token.NewID(idToken.GetIdToken())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, msgBadIDToken)
	}

	found, err := s.decider.Authorize(ctx, tokenID)

	switch {
	case err == nil:
	case errors.Is(err, decider.ErrUnknownToken):
		info.Status = tokenUnknown

		return info, nil
	default:
		return nil, status.Error(codes.Unavailable, msgStoreFailed)
	}

	info.Status = authorizationStatus(found.Status)
	info.GroupIdToken = groupIDToken(found.GroupID)

	return info, nil
}
