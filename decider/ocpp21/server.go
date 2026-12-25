package ocpp21

import (
	"context"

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

const tokenNoCredit = types.
	AuthorizationStatusEnumType_AUTHORIZATION_STATUS_ENUM_TYPE_NO_CREDIT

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

// Server is the DeciderService of OCPP 2.1 on a [decider.Decider]. Build it
// with [NewServer] and register it with
// apidecider.RegisterDeciderServiceServer. It is safe for concurrent use when
// the Decider is.
type Server struct {
	apidecider.UnimplementedDeciderServiceServer

	decider  *decider.Decider
	services Services
}

// Services holds what the Server needs next to the Decider. Each one can be
// nil.
type Services struct {
	// Costs gives the cost of a transaction. Without it no cost is known.
	Costs Costs
	// Signer gets the requests for a ChargingStationCertificate signed.
	// Without it they are Rejected.
	Signer Signer
	// V2GSigner is the Signer for a V2GCertificate.
	V2GSigner Signer
	// V2G20Signer is the Signer for a V2G20Certificate (ISO 15118-20).
	V2G20Signer Signer
	// Sessions holds the running transactions. Without it a transaction has no
	// limit, and an EV gets no charging profile.
	Sessions Sessions
	// Payments holds the ad hoc payments. Without it no receipt is given.
	Payments Payments
	// Certificates checks the contract certificates. Without it none is valid.
	Certificates Certificates
	// Contracts gives the contract certificates for an EV. Without it an EV
	// gets none.
	Contracts Contracts
}

var _ apidecider.DeciderServiceServer = (*Server)(nil)

// NewServer returns a Server that answers from dec and services.
func NewServer(dec *decider.Decider, services Services) *Server {
	return &Server{
		UnimplementedDeciderServiceServer: apidecider.
			UnimplementedDeciderServiceServer{},
		decider:  dec,
		services: services,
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
