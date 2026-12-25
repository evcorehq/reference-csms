package ocpp201

import (
	"context"
	"errors"

	apidecider "github.com/evcorehq/ocppapi/ocpp201/decider"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"github.com/evcorehq/ocppapi/ocpp201/types"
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

// Server is the DeciderService of OCPP 2.0.1 on a [decider.Decider]. Build it
// with [NewServer] and register it with
// apidecider.RegisterDeciderServiceServer. It is safe for concurrent use when
// the Decider is.
type Server struct {
	apidecider.UnimplementedDeciderServiceServer

	decider *decider.Decider
}

var _ apidecider.DeciderServiceServer = (*Server)(nil)

// NewServer returns a Server that answers from dec.
func NewServer(dec *decider.Decider) *Server {
	return &Server{
		UnimplementedDeciderServiceServer: apidecider.
			UnimplementedDeciderServiceServer{},
		decider: dec,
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
// one (E01.FR.12).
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

// SignCertificate answers Rejected: this CSMS cannot process the request
// (A02.FR.12).
func (*Server) SignCertificate(
	context.Context,
	*apidecider.SignCertificateRequest,
) (*apidecider.SignCertificateResponse, error) {
	answer := new(messages.SignCertificateResponse)
	answer.Status = types.
		GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED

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

// groupIDToken returns the groupIdToken of a group, or nil for no group. Its
// type is Central: the CSMS makes the group ids.
func groupIDToken(group token.ID) *types.IdTokenType {
	if group == "" {
		return nil
	}

	idToken := new(types.IdTokenType)
	idToken.IdToken = group.String()
	idToken.Type = types.IdTokenEnumType_ID_TOKEN_ENUM_TYPE_CENTRAL

	return idToken
}

// authorizationStatus returns the AuthorizationStatusEnumType of a token
// status. The four token statuses have the same name and meaning in OCPP
// 2.0.1. Any other status, which no token.Store holds, is Invalid.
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
