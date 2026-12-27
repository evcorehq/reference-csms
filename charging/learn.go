package charging

import (
	"context"

	command201 "github.com/evcorehq/ocppapi/ocpp201/command"
	"github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/internal/specjson"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

// The statuses of the commands that change the state.
//
//nolint:revive // the generated names are long
const (
	profileAccepted = types.
			ChargingProfileStatusEnumType_CHARGING_PROFILE_STATUS_ENUM_TYPE_ACCEPTED
	cleared = types.
		ClearChargingProfileStatusEnumType_CLEAR_CHARGING_PROFILE_STATUS_ENUM_TYPE_ACCEPTED
	transferAccepted = types.
				NotifyAllowedEnergyTransferStatusEnumType_NOTIFY_ALLOWED_ENERGY_TRANSFER_STATUS_ENUM_TYPE_ACCEPTED
)

// Invoke calls method on the engine. It remembers what the station accepted,
// and the limits that it supports.
func (s *Sessions) Invoke(
	ctx context.Context,
	method string,
	request, response any,
	options ...grpc.CallOption,
) error {
	err := s.engine.Invoke(ctx, method, request, response, options...)
	if err != nil {
		return err //nolint:wrapcheck // the caller reads the gRPC code
	}

	switch method {
	case command.CommandService_SetChargingProfile_FullMethodName,
		command201.CommandService_SetChargingProfile_FullMethodName:
		learn(request, response, s.learnProfile)
	case command.CommandService_ClearChargingProfile_FullMethodName,
		command201.CommandService_ClearChargingProfile_FullMethodName:
		learn(request, response, s.learnCleared)
	case command.CommandService_UpdateDynamicSchedule_FullMethodName:
		learn(request, response, s.learnUpdate)
	case command.CommandService_NotifyAllowedEnergyTransfer_FullMethodName:
		learn(request, response, s.learnModes)
	case command.CommandService_GetVariables_FullMethodName:
		learn(request, response, s.learnLimits)
	default:
	}

	return nil
}

// NewStream opens a stream to the engine.
//
//nolint:ireturn // the interface of gRPC
func (s *Sessions) NewStream(
	ctx context.Context,
	desc *grpc.StreamDesc,
	method string,
	options ...grpc.CallOption,
) (grpc.ClientStream, error) {
	//nolint:wrapcheck // the caller reads the gRPC code
	return s.engine.NewStream(ctx, desc, method, options...)
}

// learn calls remember with the request and the response in the types of OCPP
// 2.1. A caller may hold them in another type of the same message, and a
// station of OCPP 2.0.1 gets the ones of its version.
func learn[
	Request, Response any,
	RequestPointer interface {
		*Request
		proto.Message
	},
	ResponsePointer interface {
		*Response
		proto.Message
	},
](
	request, response any,
	remember func(RequestPointer, ResponsePointer),
) {
	sent, answer := RequestPointer(new(Request)), ResponsePointer(new(Response))

	if convert(request, sent) && convert(response, answer) {
		remember(sent, answer)
	}
}

// convert writes from, the same message as target in any type or OCPP version,
// into target.
func convert(from any, target proto.Message) bool {
	message, isMessage := from.(proto.Message)

	return isMessage && specjson.Convert(message, target) == nil
}

// learnProfile keeps an accepted charging profile: the one of a transaction,
// and the values of a dynamic one.
func (s *Sessions) learnProfile(
	request *command.SetChargingProfileRequest,
	response *command.SetChargingProfileResponse,
) {
	if response.GetStatus() != profileAccepted {
		return
	}

	s.guard.Lock()
	defer s.guard.Unlock()

	kept := s.station(request.GetStationId())
	profile := request.GetChargingProfile()

	delete(kept.dynamic, profile.GetId())

	if profile.GetChargingProfileKind() == dynamic {
		kept.dynamic[profile.GetId()] = valuesOf(profile)
	}

	running, isRunning := kept.transactions[profile.GetTransactionId()]
	if isRunning && profile.GetChargingProfilePurpose() == txProfile {
		running.profile = request
	}
}

// learnCleared forgets a charging profile that the station cleared.
func (s *Sessions) learnCleared(
	request *command.ClearChargingProfileRequest,
	response *command.ClearChargingProfileResponse,
) {
	if response.GetStatus() != cleared || request.ChargingProfileId == nil {
		return
	}

	s.guard.Lock()
	defer s.guard.Unlock()

	kept := s.station(request.GetStationId())
	delete(kept.dynamic, request.GetChargingProfileId())

	for _, running := range kept.transactions {
		if running.profile.GetChargingProfile().GetId() ==
			request.GetChargingProfileId() {
			running.profile = nil
		}
	}
}

// learnUpdate keeps the new values of a dynamic charging profile.
func (s *Sessions) learnUpdate(
	request *command.UpdateDynamicScheduleRequest,
	response *command.UpdateDynamicScheduleResponse,
) {
	if response.GetStatus() != profileAccepted {
		return
	}

	s.guard.Lock()
	defer s.guard.Unlock()

	kept := s.station(request.GetStationId())
	if _, isKnown := kept.dynamic[request.GetChargingProfileId()]; isKnown {
		kept.dynamic[request.GetChargingProfileId()] = request.
			GetScheduleUpdate()
	}
}

// learnModes keeps the energy transfers that a transaction may use from now on
// (Q02.FR.05).
func (s *Sessions) learnModes(
	request *command.NotifyAllowedEnergyTransferRequest,
	response *command.NotifyAllowedEnergyTransferResponse,
) {
	if response.GetStatus() != transferAccepted {
		return
	}

	s.guard.Lock()
	defer s.guard.Unlock()

	running, isRunning := s.station(request.GetStationId()).
		transactions[request.GetTransactionId()]
	if isRunning {
		running.modes = request.GetAllowedEnergyTransfer()
	}
}

// Dynamic returns the values that a dynamic charging profile of the station has
// now (K28.FR.07). It returns false for any other id (K28.FR.12).
func (s *Sessions) Dynamic(
	stationID string,
	profileID int32,
) (*types.ChargingScheduleUpdateType, bool) {
	s.guard.Lock()
	defer s.guard.Unlock()

	values, isKnown := s.station(stationID).dynamic[profileID]

	return values, isKnown
}

// valuesOf returns the limits and the setpoints of a dynamic charging profile.
// It has one schedule with one period (K28.FR.01).
func valuesOf(
	profile *types.ChargingProfileType,
) *types.ChargingScheduleUpdateType {
	values := new(types.ChargingScheduleUpdateType)

	for _, schedule := range profile.GetChargingSchedule() {
		for _, period := range schedule.GetChargingSchedulePeriod() {
			values.Limit = period.Limit
			values.LimitL2 = period.LimitL2
			values.LimitL3 = period.LimitL3
			values.DischargeLimit = period.DischargeLimit
			values.DischargeLimitL2 = period.DischargeLimitL2
			values.DischargeLimitL3 = period.DischargeLimitL3
			values.Setpoint = period.Setpoint
			values.SetpointL2 = period.SetpointL2
			values.SetpointL3 = period.SetpointL3
			values.SetpointReactive = period.SetpointReactive
			values.SetpointReactiveL2 = period.SetpointReactiveL2
			values.SetpointReactiveL3 = period.SetpointReactiveL3
		}
	}

	return values
}
