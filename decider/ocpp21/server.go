package ocpp21

import (
	"context"
	"errors"

	apidecider "github.com/evcorehq/ocppapi/ocpp21/decider"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/token"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The messages of the gRPC errors the Server returns.
const (
	msgStoreFailed = "store failed"
	msgBadIDToken  = "idToken is not a valid token id"
)

// The types of an idToken that the Server knows. In OCPP 2.1 the type is a text
// (IdTokenEnumStringType, Part 2, appendix 7.1).
const (
	noAuthorization = "NoAuthorization"
	central         = "Central"
)

// The statuses that the Server answers.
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

const signAccepted = types.
	GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_ACCEPTED

const signRejected = types.
	GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED

// started is the eventType of the first event of a transaction.
const started = types.
	TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_STARTED

// The certificateTypes for ISO 15118.
//
//nolint:revive // the generated names are long
const (
	v2gCertificate = types.
			CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_V2_G_CERTIFICATE
	v2g20Certificate = types.
				CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_V2_G20_CERTIFICATE
)

// Server is the DeciderService of OCPP 2.1 on a [decider.Decider]. Build it
// with [NewServer] and register it with
// apidecider.RegisterDeciderServiceServer. It is safe for concurrent use when
// the Decider is.
type Server struct {
	apidecider.UnimplementedDeciderServiceServer

	decider *decider.Decider
	costs   Costs
	signer  Signer
}

// Costs gives the cost of a transaction. A cost.Calculator21 is one.
type Costs interface {
	// TotalCost returns the cost of the transaction up to event, as a
	// decimal: the running cost for Updated, the final cost for Ended. It
	// returns false when the cost is not known.
	TotalCost(
		ctx context.Context,
		stationID string,
		event *messages.TransactionEventRequest,
	) (string, bool)
}

// Signer gets the Certificate Signing Requests of the Charging Stations
// signed. A renewal.Renewer is one.
type Signer interface {
	// SignRequest accepts the csr. An error rejects it. requestID is the
	// requestId of the request, or nil when it has none (A02.FR.25).
	SignRequest(
		ctx context.Context, stationID, csr string, requestID *int32,
	) error
}

var _ apidecider.DeciderServiceServer = (*Server)(nil)

// NewServer returns a Server that answers from dec, gives the total cost from
// costs, and gets the Certificate Signing Requests signed by signer. A nil
// costs knows no cost, and a nil signer rejects every request.
func NewServer(
	dec *decider.Decider,
	costs Costs,
	signer Signer,
) *Server {
	return &Server{
		UnimplementedDeciderServiceServer: apidecider.
			UnimplementedDeciderServiceServer{},
		decider: dec,
		costs:   costs,
		signer:  signer,
	}
}

// BootNotification gives the Charging Station the answer that the operator
// set, or Accepted (package boot).
func (s *Server) BootNotification(
	ctx context.Context,
	request *apidecider.BootNotificationRequest,
) (*apidecider.BootNotificationResponse, error) {
	answer, err := s.decider.Boot(ctx, request.GetStationId())
	if err != nil {
		return nil, status.Error(codes.Unavailable, msgStoreFailed)
	}

	return &apidecider.BootNotificationResponse{
		Status:     registrationStatus(answer.Status),
		Interval:   answer.Interval,
		StatusInfo: nil,
	}, nil
}

// registrationStatus returns the RegistrationStatusEnumType of a boot status.
func registrationStatus(
	answer boot.Status,
) types.RegistrationStatusEnumType {
	//nolint:exhaustive // StatusRejected takes the default: Rejected
	switch answer {
	case boot.StatusAccepted:
		return bootAccepted
	case boot.StatusPending:
		return bootPending
	default:
		return bootRejected
	}
}

// Authorize answers the idTokenInfo of the idToken (C01.FR.02).
func (s *Server) Authorize(
	ctx context.Context,
	request *apidecider.AuthorizeRequest,
) (*apidecider.AuthorizeResponse, error) {
	info, err := s.idTokenInfo(ctx, request.GetRequest().GetIdToken())
	if err != nil {
		return nil, err
	}

	answer := new(messages.AuthorizeResponse)
	answer.IdTokenInfo = info

	return &apidecider.AuthorizeResponse{Response: answer}, nil
}

// TransactionEvent answers the idTokenInfo of the idToken, when the event has
// one (E01.FR.12), and the totalCost when it is known: the running cost when
// the eventType is Updated (I02.FR.01), the final cost when it is Ended
// (I03.FR.02).
func (s *Server) TransactionEvent(
	ctx context.Context,
	request *apidecider.TransactionEventRequest,
) (*apidecider.TransactionEventResponse, error) {
	answer := new(messages.TransactionEventResponse)

	if idToken := request.GetRequest().GetIdToken(); idToken != nil {
		info, err := s.idTokenInfo(ctx, idToken)
		if err != nil {
			return nil, err
		}

		answer.IdTokenInfo = info
	}

	if s.costs != nil && request.GetRequest().GetEventType() != started {
		total, isKnown := s.costs.TotalCost(
			ctx, request.GetStationId(), request.GetRequest(),
		)
		if isKnown {
			answer.TotalCost = &total
		}
	}

	return &apidecider.TransactionEventResponse{Response: answer}, nil
}

// DataTransfer answers UnknownVendorId: this CSMS knows no vendorId
// (P02.FR.06).
func (*Server) DataTransfer(
	context.Context,
	*apidecider.DataTransferRequest,
) (*apidecider.DataTransferResponse, error) {
	answer := new(messages.DataTransferResponse)
	answer.Status = unknownVendorID

	return &apidecider.DataTransferResponse{Response: answer}, nil
}

// SignCertificate answers Accepted when the signer accepts the request
// (A02.FR.11), and Rejected otherwise (A02.FR.12). It rejects a request for a
// V2GCertificate or a V2G20Certificate, because this CSMS does not serve ISO
// 15118.
func (s *Server) SignCertificate(
	ctx context.Context,
	request *apidecider.SignCertificateRequest,
) (*apidecider.SignCertificateResponse, error) {
	answer := new(messages.SignCertificateResponse)
	answer.Status = signRejected

	sign := request.GetRequest()
	if s.signer == nil ||
		sign.GetCertificateType() == v2gCertificate ||
		sign.GetCertificateType() == v2g20Certificate {
		return &apidecider.SignCertificateResponse{Response: answer}, nil
	}

	err := s.signer.SignRequest(
		ctx, request.GetStationId(), sign.GetCsr(), sign.RequestId,
	)
	if err == nil {
		answer.Status = signAccepted
	}

	return &apidecider.SignCertificateResponse{Response: answer}, nil
}

// idTokenInfo returns the idTokenInfo of idToken from the token table. A store
// failure is the gRPC error Unavailable, and an idToken that is no token id is
// InvalidArgument.
func (s *Server) idTokenInfo(
	ctx context.Context,
	idToken *types.IdTokenType,
) (*types.IdTokenInfoType, error) {
	info := new(types.IdTokenInfoType)

	if idToken.GetType() == noAuthorization {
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

// groupIDToken returns the groupIdToken of a group, or nil for no group. Its
// type is Central: the CSMS makes the group ids.
func groupIDToken(group token.ID) *types.IdTokenType {
	if group == "" {
		return nil
	}

	idToken := new(types.IdTokenType)
	idToken.IdToken = group.String()
	idToken.Type = central

	return idToken
}

// authorizationStatus returns the AuthorizationStatusEnumType of a token
// status. The four token statuses have the same name and meaning in OCPP
// 2.1. Any other status, which no token.Store holds, is Invalid.
func authorizationStatus(
	tokenStatus token.Status,
) types.AuthorizationStatusEnumType {
	//nolint:exhaustive // StatusInvalid takes the default: Invalid
	switch tokenStatus {
	case token.StatusAccepted:
		return tokenAccepted
	case token.StatusBlocked:
		return tokenBlocked
	case token.StatusExpired:
		return tokenExpired
	default:
		return tokenInvalid
	}
}
