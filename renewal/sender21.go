package renewal

import (
	"context"

	"github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/grpc"
)

// Commands21 sends a signed certificate to a Charging Station. The client of
// the Command API of OCPP 2.1 is one.
type Commands21 interface {
	CertificateSigned(
		ctx context.Context,
		request *command.CertificateSignedRequest,
		options ...grpc.CallOption,
	) (*command.CertificateSignedResponse, error)
}

// The status Accepted and the certificateType of the certificates that a
// [Renewer] gets signed.
//
//nolint:revive // the generated names are long
const (
	accepted21 = types.
			CertificateSignedStatusEnumType_CERTIFICATE_SIGNED_STATUS_ENUM_TYPE_ACCEPTED
	stationCertificate21 = types.
				CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_CHARGING_STATION_CERTIFICATE
	v2gCertificate21 = types.
				CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_V2_G_CERTIFICATE
	v2g20Certificate21 = types.
				CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_V2_G20_CERTIFICATE
)

// OCPP21 returns the Sender for the Charging Stations of OCPP 2.1. It sets
// the certificateType to ChargingStationCertificate (A02.FR.14), and sends
// the requestId of the request (A02.FR.25).
func OCPP21(commands Commands21) Sender {
	return sender21(commands, stationCertificate21)
}

// V2G21 is [OCPP21] for the V2G certificates of the Charging Stations. It sets
// the certificateType to V2GCertificate.
func V2G21(commands Commands21) Sender {
	return sender21(commands, v2gCertificate21)
}

// V2G20For21 is [V2G21] for the V2G certificates of ISO 15118-20. It sets the
// certificateType to V2G20Certificate.
func V2G20For21(commands Commands21) Sender {
	return sender21(commands, v2g20Certificate21)
}

// sender21 returns the Sender for one certificateType.
func sender21(
	commands Commands21,
	use types.CertificateSigningUseEnumType,
) Sender {
	return func(
		ctx context.Context, stationID, chain string, requestID *int32,
	) (bool, error) {
		answer, err := commands.CertificateSigned(
			ctx, &command.CertificateSignedRequest{
				StationId:        stationID,
				CertificateChain: chain,
				CertificateType:  use,
				RequestId:        requestID,
				CustomData:       nil,
			},
		)

		//nolint:wrapcheck // the Renewer wraps it
		return answer.GetStatus() == accepted21, err
	}
}
