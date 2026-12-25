package ocpp21

import (
	"context"

	apidecider "github.com/evcorehq/ocppapi/ocpp21/decider"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/payment"
)

// The generic answers.
const (
	accepted = types.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_ACCEPTED
	rejected = types.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED
)

//nolint:revive // the generated name is long
const needsRejected = types.
	NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_REJECTED

const profileAccepted = types.
	ChargingProfileStatusEnumType_CHARGING_PROFILE_STATUS_ENUM_TYPE_ACCEPTED

const profileRejected = types.
	ChargingProfileStatusEnumType_CHARGING_PROFILE_STATUS_ENUM_TYPE_REJECTED

// invalidProfile is the reasonCode for a charging profile that is not dynamic
// (K28.FR.12).
const invalidProfile = "InvalidProfile"

// genericStatus returns Accepted or Rejected.
//
//nolint:revive // the flag is the answer
func genericStatus(isAccepted bool) types.GenericStatusEnumType {
	if isAccepted {
		return accepted
	}

	return rejected
}

// NotifyEVChargingNeeds answers from the running transaction on the EVSE (use
// cases K15 to K20). The charging profile follows after the answer.
func (s *Server) NotifyEVChargingNeeds(
	_ context.Context,
	request *apidecider.NotifyEVChargingNeedsRequest,
) (*apidecider.NotifyEVChargingNeedsResponse, error) {
	answer := new(messages.NotifyEVChargingNeedsResponse)
	answer.Status = needsRejected

	if s.services.Sessions != nil {
		answer.Status = s.services.Sessions.Needs(
			request.GetStationId(), request.GetRequest(),
		)
	}

	return &apidecider.NotifyEVChargingNeedsResponse{Response: answer}, nil
}

// NotifyEVChargingSchedule answers Accepted when the schedule of the EV is
// within the charging profile of the CSMS (K15.FR.11), and Rejected otherwise
// (K15.FR.12).
func (s *Server) NotifyEVChargingSchedule(
	_ context.Context,
	request *apidecider.NotifyEVChargingScheduleRequest,
) (*apidecider.NotifyEVChargingScheduleResponse, error) {
	answer := new(messages.NotifyEVChargingScheduleResponse)
	answer.Status = genericStatus(
		s.services.Sessions == nil || s.services.Sessions.Schedule(
			request.GetStationId(), request.GetRequest(),
		),
	)

	return &apidecider.NotifyEVChargingScheduleResponse{
		Response: answer,
	}, nil
}

// PullDynamicScheduleUpdate answers the values of a dynamic charging profile
// that the CSMS sent (K28.FR.07), and Rejected for any other one (K28.FR.12).
func (s *Server) PullDynamicScheduleUpdate(
	_ context.Context,
	request *apidecider.PullDynamicScheduleUpdateRequest,
) (*apidecider.PullDynamicScheduleUpdateResponse, error) {
	answer := new(messages.PullDynamicScheduleUpdateResponse)

	if s.services.Sessions != nil {
		values, isDynamic := s.services.Sessions.Dynamic(
			request.GetStationId(), request.GetRequest().GetChargingProfileId(),
		)
		if isDynamic {
			answer.Status = profileAccepted
			answer.ScheduleUpdate = values

			return &apidecider.PullDynamicScheduleUpdateResponse{
				Response: answer,
			}, nil
		}
	}

	reason := new(types.StatusInfoType)
	reason.ReasonCode = invalidProfile

	answer.Status = profileRejected
	answer.StatusInfo = reason

	return &apidecider.PullDynamicScheduleUpdateResponse{Response: answer}, nil
}

// OpenPeriodicEventStream answers Accepted: the values of each stream go to the
// Events API of the engine (N11.FR.03).
func (*Server) OpenPeriodicEventStream(
	context.Context,
	*apidecider.OpenPeriodicEventStreamRequest,
) (*apidecider.OpenPeriodicEventStreamResponse, error) {
	answer := new(messages.OpenPeriodicEventStreamResponse)
	answer.Status = accepted

	return &apidecider.OpenPeriodicEventStreamResponse{Response: answer}, nil
}

// VatNumberValidation answers Accepted for a VAT number of the European Union
// (C18.FR.09), with the evseId of the request (C18.FR.10).
func (*Server) VatNumberValidation(
	_ context.Context,
	request *apidecider.VatNumberValidationRequest,
) (*apidecider.VatNumberValidationResponse, error) {
	answer := new(messages.VatNumberValidationResponse)
	answer.VatNumber = request.GetRequest().GetVatNumber()
	answer.EvseId = request.GetRequest().EvseId
	answer.Status = genericStatus(payment.IsVATNumber(answer.GetVatNumber()))

	return &apidecider.VatNumberValidationResponse{Response: answer}, nil
}

// NotifySettlement keeps the settlement, and answers the receiptUrl when the
// CSMS gives the receipt (C21.FR.03).
func (s *Server) NotifySettlement(
	_ context.Context,
	request *apidecider.NotifySettlementRequest,
) (*apidecider.NotifySettlementResponse, error) {
	answer := new(messages.NotifySettlementResponse)
	settlement := request.GetRequest()

	if s.services.Payments != nil && s.services.Payments.Notify(settlement) {
		receipt := s.services.Payments.ReceiptURL(settlement.GetPspRef())
		if receipt != "" {
			answer.ReceiptUrl = &receipt
		}
	}

	return &apidecider.NotifySettlementResponse{Response: answer}, nil
}
