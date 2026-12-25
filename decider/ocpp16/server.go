package ocpp16

import (
	"context"
	"errors"

	apidecider "github.com/evcorehq/ocppapi/ocpp16/decider"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/token"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// HeartbeatInterval is the interval, in seconds, that BootNotification.conf
// gives an accepted Charge Point. The spec leaves the value to the Central
// System (section 6.3, interval).
const HeartbeatInterval = 60

// The messages of the gRPC errors the Server returns.
const (
	msgStoreFailed = "token store failed"
	msgBadIDTag    = "idTag is not a valid token id"
)

// Server is the DeciderService of OCPP 1.6 on a [decider.Decider]. Build it
// with [NewServer] and register it with
// apidecider.RegisterDeciderServiceServer. It is safe for concurrent use
// when the Decider is.
type Server struct {
	apidecider.UnimplementedDeciderServiceServer

	decider *decider.Decider
	signer  Signer
}

// Signer gets the Certificate Signing Requests of the Charge Points signed. A
// renewal.Renewer is one.
type Signer interface {
	// SignCertificate accepts the csr of a SignCertificate.req and returns
	// before it is signed. An error means that it is not accepted.
	SignCertificate(ctx context.Context, stationID, csr string) error
}

var _ apidecider.DeciderServiceServer = (*Server)(nil)

// NewServer returns a Server that answers from dec, and gives the Certificate
// Signing Requests to signer. A nil signer means that this CSMS has no
// Certificate Authority: it rejects every request.
func NewServer(dec *decider.Decider, signer Signer) *Server {
	return &Server{
		UnimplementedDeciderServiceServer: apidecider.
			UnimplementedDeciderServiceServer{},
		decider: dec,
		signer:  signer,
	}
}

// BootNotification accepts the Charge Point with [HeartbeatInterval].
//
// The engine calls the Decider only for a Charge Point it admitted by its
// identity, so the Server keeps no station table of its own. In M1 the
// engine admits every identity that connects, so every Charge Point is
// Accepted; "known stations only" holds once the engine refuses unknown
// identities through its Administration API.
func (*Server) BootNotification(
	context.Context,
	*apidecider.BootNotificationRequest,
) (*apidecider.BootNotificationResponse, error) {
	return &apidecider.BootNotificationResponse{
		Status:   types.RegistrationStatus_REGISTRATION_STATUS_ACCEPTED,
		Interval: HeartbeatInterval,
	}, nil
}

// Authorize answers the idTagInfo of the idTag.
func (s *Server) Authorize(
	ctx context.Context,
	request *apidecider.AuthorizeRequest,
) (*apidecider.AuthorizeResponse, error) {
	info, err := s.idTagInfo(ctx, request.GetIdTag())
	if err != nil {
		return nil, err
	}

	return &apidecider.AuthorizeResponse{IdTagInfo: info}, nil
}

// StartTransaction answers the idTagInfo of the idTag that starts the
// transaction.
func (s *Server) StartTransaction(
	ctx context.Context,
	request *apidecider.StartTransactionRequest,
) (*apidecider.StartTransactionResponse, error) {
	info, err := s.idTagInfo(ctx, request.GetIdTag())
	if err != nil {
		return nil, err
	}

	return &apidecider.StartTransactionResponse{IdTagInfo: info}, nil
}

// StopTransaction answers the idTagInfo of the idTag that stops the
// transaction.
func (s *Server) StopTransaction(
	ctx context.Context,
	request *apidecider.StopTransactionRequest,
) (*apidecider.StopTransactionResponse, error) {
	info, err := s.idTagInfo(ctx, request.GetIdTag())
	if err != nil {
		return nil, err
	}

	return &apidecider.StopTransactionResponse{IdTagInfo: info}, nil
}

// DataTransfer answers UnknownVendorId: "If the recipient of the request
// has no implementation for the specific vendorId it SHALL return a status
// 'UnknownVendor' and the data element SHALL not be present" (section
// 4.3).
func (*Server) DataTransfer(
	context.Context,
	*apidecider.DataTransferRequest,
) (*apidecider.DataTransferResponse, error) {
	return &apidecider.DataTransferResponse{
		Status: types.DataTransferStatus_DATA_TRANSFER_STATUS_UNKNOWN_VENDOR_ID,
		Data:   nil,
	}, nil
}

// SignCertificate answers Accepted when the Signer accepts the request, and
// Rejected otherwise (OCPP 1.6 Security Whitepaper, A02.FR.11 and A02.FR.12).
func (s *Server) SignCertificate(
	ctx context.Context,
	request *apidecider.SignCertificateRequest,
) (*apidecider.SignCertificateResponse, error) {
	answer := apidecider.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED

	if s.signer != nil {
		err := s.signer.SignCertificate(
			ctx, request.GetStationId(), request.GetCsr(),
		)
		if err == nil {
			answer = apidecider.
				GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_ACCEPTED
		}
	}

	return &apidecider.SignCertificateResponse{Status: answer}, nil
}

// idTagInfo returns the idTagInfo of idTag from the token table. An idTag
// the table does not hold is Invalid. A store failure is the gRPC error
// Unavailable, and an idTag that is no token id is InvalidArgument.
func (s *Server) idTagInfo(
	ctx context.Context,
	idTag string,
) (*types.IdTagInfo, error) {
	tokenID, err := token.NewID(idTag)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, msgBadIDTag)
	}

	found, err := s.decider.Authorize(ctx, tokenID)

	switch {
	case err == nil:
	case errors.Is(err, decider.ErrUnknownToken):
		found = token.StatusInvalid
	default:
		return nil, status.Error(codes.Unavailable, msgStoreFailed)
	}

	return &types.IdTagInfo{
		ExpiryDate:  nil,
		ParentIdTag: nil,
		Status:      authorizationStatus(found),
	}, nil
}

// authorizationStatus returns the OCPP 1.6 AuthorizationStatus (section
// 7.2) of a token status. The four token statuses have the same name and
// meaning in OCPP 1.6. Any other status, which no token.Store holds, is
// Invalid.
func authorizationStatus(tokenStatus token.Status) types.AuthorizationStatus {
	//nolint:exhaustive // StatusInvalid takes the default: Invalid
	switch tokenStatus {
	case token.StatusAccepted:
		return types.AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED
	case token.StatusBlocked:
		return types.AuthorizationStatus_AUTHORIZATION_STATUS_BLOCKED
	case token.StatusExpired:
		return types.AuthorizationStatus_AUTHORIZATION_STATUS_EXPIRED
	default:
		return types.AuthorizationStatus_AUTHORIZATION_STATUS_INVALID
	}
}
