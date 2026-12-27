//go:build !unit && !integration

package renewal_test

import (
	"context"
	"errors"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp201/command"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	"github.com/evcorehq/reference-csms/renewal"
	"google.golang.org/grpc"
)

// commands201 is the Command API of OCPP 2.0.1 with a Charging Station that
// answers status.
type commands201 struct {
	err    error
	got    *command.CertificateSignedRequest
	status types.CertificateSignedStatusEnumType
}

func (c *commands201) CertificateSigned(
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

// The Charging Station gets the chain with the certificateType
// ChargingStationCertificate (A02.FR.14), and its status is the answer.
func TestOCPP201(t *testing.T) {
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
		chain = "CHAIN"
	)

	for _, test := range []struct {
		build  func(renewal.Commands201) renewal.Sender
		err    error
		use    types.CertificateSigningUseEnumType
		status types.CertificateSignedStatusEnumType
		want   bool
	}{
		{renewal.OCPP201, nil, forStation, accepted, true},
		{renewal.OCPP201, nil, forStation, rejected, false},
		{renewal.OCPP201, errEngine, forStation, accepted, false},
		{renewal.V2G201, nil, forV2G, accepted, true},
	} {
		commands := &commands201{err: test.err, got: nil, status: test.status}

		got, err := test.build(commands)(
			t.Context(), stationID, chain, nil,
		)
		if got != test.want || !errors.Is(err, test.err) {
			t.Errorf("%v: %t, %v; want %t, %v",
				test.status, got, err, test.want, test.err)
		}

		if commands.got.GetStationId() != stationID ||
			commands.got.GetCertificateChain() != chain ||
			commands.got.GetCertificateType() != test.use {
			t.Errorf("request = %v", commands.got)
		}
	}
}
