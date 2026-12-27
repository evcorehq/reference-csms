package renewal

import (
	"context"

	command16 "github.com/evcorehq/ocppapi/ocpp16/command"
	command201 "github.com/evcorehq/ocppapi/ocpp201/command"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	"google.golang.org/grpc"
)

// Sender sends a certificate chain to a station with CertificateSigned, and
// says whether the station accepted it. requestID is the one of the request, or
// nil when it has none: only OCPP 2.1 has it.
type Sender func(
	ctx context.Context,
	stationID string,
	chain string,
	requestID *int32,
) (accepted bool, err error)

// Commands16 sends a signed certificate to a Charge Point. The client of the
// Command API of OCPP 1.6 is one.
type Commands16 interface {
	CertificateSigned(
		ctx context.Context,
		request *command16.CertificateSignedRequest,
		options ...grpc.CallOption,
	) (*command16.CertificateSignedResponse, error)
}

// Commands201 sends a signed certificate to a Charging Station. The client of
// the Command API of OCPP 2.0.1 is one.
type Commands201 interface {
	CertificateSigned(
		ctx context.Context,
		request *command201.CertificateSignedRequest,
		options ...grpc.CallOption,
	) (*command201.CertificateSignedResponse, error)
}

// The status Accepted of CertificateSigned in each version.
//
//nolint:revive // the generated names are long
const (
	accepted16 = command16.
			CertificateSignedStatusEnumType_CERTIFICATE_SIGNED_STATUS_ENUM_TYPE_ACCEPTED
	accepted201 = types.
			CertificateSignedStatusEnumType_CERTIFICATE_SIGNED_STATUS_ENUM_TYPE_ACCEPTED
)

// The certificateTypes of OCPP 2.0.1.
//
//nolint:revive // the generated names are long
const (
	stationCertificate201 = types.
				CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_CHARGING_STATION_CERTIFICATE
	v2gCertificate201 = types.
				CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_V2_G_CERTIFICATE
)

// OCPP16 returns the Sender for the Charge Points of OCPP 1.6.
func OCPP16(commands Commands16) Sender {
	return func(
		ctx context.Context, stationID, chain string, _ *int32,
	) (bool, error) {
		answer, err := commands.CertificateSigned(
			ctx, &command16.CertificateSignedRequest{
				StationId:        stationID,
				CertificateChain: chain,
			},
		)

		//nolint:wrapcheck // the Renewer wraps it
		return answer.GetStatus() == accepted16, err
	}
}

// OCPP201 returns the Sender for the Charging Stations of OCPP 2.0.1. It sets
// the certificateType to ChargingStationCertificate (A02.FR.14).
func OCPP201(commands Commands201) Sender {
	return sender201(commands, stationCertificate201)
}

// V2G201 is [OCPP201] for the V2G certificates of the Charging Stations. It
// sets the certificateType to V2GCertificate.
func V2G201(commands Commands201) Sender {
	return sender201(commands, v2gCertificate201)
}

// sender201 returns the Sender for one certificateType.
func sender201(
	commands Commands201,
	use types.CertificateSigningUseEnumType,
) Sender {
	return func(
		ctx context.Context, stationID, chain string, _ *int32,
	) (bool, error) {
		answer, err := commands.CertificateSigned(
			ctx, &command201.CertificateSignedRequest{
				StationId:        stationID,
				CertificateChain: chain,
				CertificateType:  use,
				CustomData:       nil,
			},
		)

		//nolint:wrapcheck // the Renewer wraps it
		return answer.GetStatus() == accepted201, err
	}
}
