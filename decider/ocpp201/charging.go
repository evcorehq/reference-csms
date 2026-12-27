package ocpp201

import (
	"context"

	apidecider "github.com/evcorehq/ocppapi/ocpp201/decider"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	messages21 "github.com/evcorehq/ocppapi/ocpp21/messages"
	types21 "github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/internal/specjson"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// The generic answers.
const (
	accepted = types.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_ACCEPTED
	rejected = types.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED
)

// The answers to the charging needs of an EV.
//
//nolint:revive // the generated names are long
const (
	needsAccepted = types.
			NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_ACCEPTED
	needsRejected = types.
			NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_REJECTED
	needsAccepted21 = types21.
			NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_ACCEPTED
)

// genericStatus returns Accepted or Rejected.
//
//nolint:revive // the flag is the answer
func genericStatus(isAccepted bool) types.GenericStatusEnumType {
	if isAccepted {
		return accepted
	}

	return rejected
}

// convert writes a message or data type of a station into the same one of OCPP
// 2.1. One that breaks a rule of the spec is the gRPC error InvalidArgument.
func convert(from, target proto.Message) error {
	err := specjson.Convert(from, target)
	if err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}

	return nil
}

// NotifyEVChargingNeeds answers from the running transaction on the EVSE (use
// cases K15 and K17). The charging profile follows after the answer.
func (s *Server) NotifyEVChargingNeeds(
	_ context.Context,
	request *apidecider.NotifyEVChargingNeedsRequest,
) (*apidecider.NotifyEVChargingNeedsResponse, error) {
	answer := new(messages.NotifyEVChargingNeedsResponse)
	answer.Status = needsRejected

	if s.services.Sessions != nil {
		needs := new(messages21.NotifyEVChargingNeedsRequest)

		err := convert(request.GetRequest(), needs)
		if err != nil {
			return nil, err
		}

		given := s.services.Sessions.Needs(request.GetStationId(), needs)
		if given == needsAccepted21 {
			answer.Status = needsAccepted
		}
	}

	return &apidecider.NotifyEVChargingNeedsResponse{Response: answer}, nil
}

// NotifyEVChargingSchedule answers Accepted when the schedule of the EV is
// within the charging profile of the CSMS (K15.FR.11), and Rejected otherwise
// (K15.FR.12). The id of the schedule says which one of the CSMS the EV
// selected (K15.FR.19).
func (s *Server) NotifyEVChargingSchedule(
	_ context.Context,
	request *apidecider.NotifyEVChargingScheduleRequest,
) (*apidecider.NotifyEVChargingScheduleResponse, error) {
	isWithin := true

	if s.services.Sessions != nil {
		schedule := new(messages21.NotifyEVChargingScheduleRequest)

		err := convert(request.GetRequest(), schedule)
		if err != nil {
			return nil, err
		}

		selected := schedule.GetChargingSchedule().GetId()
		schedule.SelectedChargingScheduleId = &selected

		isWithin = s.services.Sessions.Schedule(
			request.GetStationId(), schedule,
		)
	}

	answer := new(messages.NotifyEVChargingScheduleResponse)
	answer.Status = genericStatus(isWithin)

	return &apidecider.NotifyEVChargingScheduleResponse{Response: answer}, nil
}
