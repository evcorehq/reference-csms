package ocpp16

import (
	"context"
	"errors"

	apidecider "github.com/evcorehq/ocppapi/ocpp16/decider"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/token"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// maxIDTag is the longest idTag and parentIdTag (CiString20Type, section 7.15).
const maxIDTag = 20

// The messages of the gRPC errors the Server returns.
const (
	msgStoreFailed = "store failed"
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

// BootNotification gives the Charge Point the answer that the operator set, or
// Accepted (package boot).
func (s *Server) BootNotification(
	ctx context.Context,
	request *apidecider.BootNotificationRequest,
) (*apidecider.BootNotificationResponse, error) {
	answer, err := s.decider.Boot(ctx, request.GetStationId())
	if err != nil {
		return nil, status.Error(codes.Unavailable, msgStoreFailed)
	}

	return &apidecider.BootNotificationResponse{
		Status:   registrationStatus(answer.Status),
		Interval: answer.Interval,
	}, nil
}

// registrationStatus returns the OCPP 1.6 RegistrationStatus (section 7.35) of
// a boot status.
func registrationStatus(answer boot.Status) types.RegistrationStatus {
	//nolint:exhaustive // StatusRejected takes the default: Rejected
	switch answer {
	case boot.StatusAccepted:
		return types.RegistrationStatus_REGISTRATION_STATUS_ACCEPTED
	case boot.StatusPending:
		return types.RegistrationStatus_REGISTRATION_STATUS_PENDING
	default:
		return types.RegistrationStatus_REGISTRATION_STATUS_REJECTED
	}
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
		found.Status = token.StatusInvalid
	default:
		return nil, status.Error(codes.Unavailable, msgStoreFailed)
	}

	return &types.IdTagInfo{
		ExpiryDate:  nil,
		ParentIdTag: parentIDTag(found.GroupID),
		Status:      authorizationStatus(found.Status),
	}, nil
}

// parentIDTag returns the parentIdTag of a group, or nil for no group. A
// group id that is too long for OCPP 1.6 counts as none.
func parentIDTag(group token.ID) *string {
	if group == "" || len(group) > maxIDTag {
		return nil
	}

	return new(group.String())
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
