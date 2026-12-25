//go:build !unit && !integration

package renewal_test

import (
	"context"
	"errors"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/renewal"
	"google.golang.org/grpc"
)

// commands21 is the Command API of OCPP 2.1 with a Charging Station that
// answers status.
type commands21 struct {
	err    error
	got    *command.CertificateSignedRequest
	status types.CertificateSignedStatusEnumType
}

func (c *commands21) CertificateSigned(
	_ context.Context,
	request *command.CertificateSignedRequest,
	_ ...grpc.CallOption,
) (*command.CertificateSignedResponse, error) {
	c.got = request

	if c.err != nil {
		return nil, c.err
	}

	answer := new(command.CertificateSignedResponse)
	answer.Status = c.status

	return answer, nil
}

// The Charging Station gets the chain with the certificateType of its request
// (A02.FR.14) and the requestId of the request
// (A02.FR.25), and its status is the answer.
//
//nolint:revive // the generated names are long
func TestOCPP21(t *testing.T) {
	t.Parallel()

	const (
		accepted = types.
				CertificateSignedStatusEnumType_CERTIFICATE_SIGNED_STATUS_ENUM_TYPE_ACCEPTED
		rejected = types.
				CertificateSignedStatusEnumType_CERTIFICATE_SIGNED_STATUS_ENUM_TYPE_REJECTED
		forStation = types.
				CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_CHARGING_STATION_CERTIFICATE
		forV2G = types.
			CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_V2_G_CERTIFICATE
		forV2G20 = types.
				CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_V2_G20_CERTIFICATE
		chain = "CHAIN"
	)

	requestID := int32(7)

	for _, test := range []struct {
		build  func(renewal.Commands21) renewal.Sender
		err    error
		use    types.CertificateSigningUseEnumType
		status types.CertificateSignedStatusEnumType
		want   bool
	}{
		{renewal.OCPP21, nil, forStation, accepted, true},
		{renewal.OCPP21, nil, forStation, rejected, false},
		{renewal.OCPP21, errEngine, forStation, accepted, false},
		{renewal.V2G21, nil, forV2G, accepted, true},
		{renewal.V2G20For21, nil, forV2G20, accepted, true},
	} {
		commands := &commands21{err: test.err, got: nil, status: test.status}

		got, err := test.build(commands)(
			t.Context(), stationID, chain, &requestID,
		)
		if got != test.want || !errors.Is(err, test.err) {
			t.Errorf("%v: %t, %v; want %t, %v",
				test.status, got, err, test.want, test.err)
		}

		if commands.got.GetStationId() != stationID ||
			commands.got.GetCertificateChain() != chain ||
			commands.got.GetCertificateType() != test.use ||
			commands.got.GetRequestId() != requestID {
			t.Errorf("request = %v", commands.got)
		}
	}
}
