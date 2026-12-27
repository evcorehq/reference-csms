package ocpp201

import (
	"context"

	apidecider "github.com/evcorehq/ocppapi/ocpp201/decider"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	messages21 "github.com/evcorehq/ocppapi/ocpp21/messages"
	types21 "github.com/evcorehq/ocppapi/ocpp21/types"
)

//nolint:revive // the generated names are long
const (
	statusAccepted = types.
			GetCertificateStatusEnumType_GET_CERTIFICATE_STATUS_ENUM_TYPE_ACCEPTED
	statusFailed = types.
			GetCertificateStatusEnumType_GET_CERTIFICATE_STATUS_ENUM_TYPE_FAILED
	contractAccepted = types.
				Iso15118EVCertificateStatusEnumType_ISO15118EV_CERTIFICATE_STATUS_ENUM_TYPE_ACCEPTED
	contractFailed = types.
			Iso15118EVCertificateStatusEnumType_ISO15118EV_CERTIFICATE_STATUS_ENUM_TYPE_FAILED
)

// SignCertificate answers Accepted when the signer for the certificateType
// accepts the request (A02.FR.11), and Rejected otherwise (A02.FR.12).
func (s *Server) SignCertificate(
	ctx context.Context,
	request *apidecider.SignCertificateRequest,
) (*apidecider.SignCertificateResponse, error) {
	sign := request.GetRequest()
	answer := new(messages.SignCertificateResponse)
	signer := s.signer(sign.GetCertificateType())

	answer.Status = genericStatus(signer != nil && signer.SignCertificate(
		ctx, request.GetStationId(), sign.GetCsr(),
	) == nil)

	return &apidecider.SignCertificateResponse{Response: answer}, nil
}

// signer returns the Signer for a certificateType, or nil. No certificateType
// means ChargingStationCertificate.
//
//nolint:ireturn,revive // long generated names, and the services hold interfaces
func (s *Server) signer(use types.CertificateSigningUseEnumType) Signer {
	switch use {
	case types.CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_UNSPECIFIED,
		types.CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_CHARGING_STATION_CERTIFICATE:
		return s.services.Signer
	case types.CertificateSigningUseEnumType_CERTIFICATE_SIGNING_USE_ENUM_TYPE_V2_G_CERTIFICATE:
		return s.services.V2GSigner
	default:
		return nil
	}
}

// GetCertificateStatus answers the OCSP response for a certificate (M06.FR.02
// and M06.FR.03), and Failed when the responder does not give it (M06.FR.04).
func (s *Server) GetCertificateStatus(
	ctx context.Context,
	request *apidecider.GetCertificateStatusRequest,
) (*apidecider.GetCertificateStatusResponse, error) {
	answer := new(messages.GetCertificateStatusResponse)
	answer.Status = statusFailed

	if s.services.Certificates != nil {
		data := new(types21.OCSPRequestDataType)

		err := convert(request.GetRequest().GetOcspRequestData(), data)
		if err != nil {
			return nil, err
		}

		result, err := s.services.Certificates.Status(ctx, data)
		if err == nil {
			answer.Status = statusAccepted
			answer.OcspResult = &result
		}
	}

	return &apidecider.GetCertificateStatusResponse{Response: answer}, nil
}

// Get15118EVCertificate answers the contract certificate for the EV (use
// cases M01 and M02), and Failed when there is none.
func (s *Server) Get15118EVCertificate(
	ctx context.Context,
	request *apidecider.Get15118EVCertificateRequest,
) (*apidecider.Get15118EVCertificateResponse, error) {
	answer := new(messages.Get15118EVCertificateResponse)
	answer.Status = contractFailed

	if s.services.Contracts != nil {
		converted := new(messages21.Get15118EVCertificateRequest)

		err := convert(request.GetRequest(), converted)
		if err != nil {
			return nil, err
		}

		exi, _, err := s.services.Contracts.Next(
			ctx, request.GetStationId(), converted,
		)
		if err == nil {
			answer.Status = contractAccepted
			answer.ExiResponse = exi
		}
	}

	return &apidecider.Get15118EVCertificateResponse{Response: answer}, nil
}
