package charging

import (
	"math/big"
	"slices"
	"time"

	"github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The answers to the charging needs of an EV.
//
//nolint:revive // the generated names are long
const (
	needsAccepted = types.
			NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_ACCEPTED
	needsRejected = types.
			NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_REJECTED
	needsNoProfile = types.
			NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_NO_CHARGING_PROFILE
)

// The energy transfers in two directions.
//
//nolint:revive // the generated names are long
const (
	acBPT     = types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_AC_BPT
	acBPTDER  = types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_AC_BPT_DER
	dcBPT     = types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_DC_BPT
	dcACDPBPT = types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_DC_ACDP_BPT
)

const (
	// firstProfileID is the id of the first charging profile that Sessions
	// makes. The ids below it are for the operator.
	firstProfileID = 1_000_000
	// scheduleID is the id of the only schedule in a profile.
	scheduleID = 1
	// defaultPower is the limit, in W, for an EV that names no power.
	defaultPower = "11000"
)

// The parts of a charging profile.
//
//nolint:revive // the generated names are long
const (
	txProfile = types.
			ChargingProfilePurposeEnumType_CHARGING_PROFILE_PURPOSE_ENUM_TYPE_TX_PROFILE
	absolute = types.
			ChargingProfileKindEnumType_CHARGING_PROFILE_KIND_ENUM_TYPE_ABSOLUTE
	dynamic = types.
		ChargingProfileKindEnumType_CHARGING_PROFILE_KIND_ENUM_TYPE_DYNAMIC
	dynamicControl = types.
			ControlModeEnumType_CONTROL_MODE_ENUM_TYPE_DYNAMIC_CONTROL
	// noControl is for an EV with ISO 15118-2, which has no control modes.
	noControl = types.
			ControlModeEnumType_CONTROL_MODE_ENUM_TYPE_UNSPECIFIED
	centralSetpoint = types.
			OperationModeEnumType_OPERATION_MODE_ENUM_TYPE_CENTRAL_SETPOINT
	watt = types.
		ChargingRateUnitEnumType_CHARGING_RATE_UNIT_ENUM_TYPE_W
	ampere = types.
		ChargingRateUnitEnumType_CHARGING_RATE_UNIT_ENUM_TYPE_A
)

// ProvideProfiles says whether an EV on the station gets a charging profile for
// its charging needs. It does until the operator says no.
func (s *Sessions) ProvideProfiles(stationID string, provide bool) {
	s.guard.Lock()
	defer s.guard.Unlock()

	s.station(stationID).noProfiles = !provide
}

// Needs answers the charging needs of an EV, and sends the charging profile
// after the answer. The answer is Rejected when no transaction runs on the
// EVSE, or when the driver may not use the energy transfer (K19.FR.15 and
// Q01.FR.04). When the operator turned the profiles off it is Rejected too
// (K15.FR.04), or NoChargingProfile for an EV with a control mode of ISO
// 15118-20 (K18.FR.04 and K19.FR.04).
func (s *Sessions) Needs(
	stationID string,
	request *messages.NotifyEVChargingNeedsRequest,
) types.NotifyEVChargingNeedsStatusEnumType {
	s.guard.Lock()
	defer s.guard.Unlock()

	kept := s.station(stationID)
	needs := request.GetChargingNeeds()

	transactionID, running := kept.on(request.GetEvseId())
	if running == nil || !running.allows(needs.GetRequestedEnergyTransfer()) {
		return needsRejected
	}

	if kept.noProfiles {
		if needs.GetControlMode() != noControl {
			return needsNoProfile
		}

		return needsRejected
	}

	profile := newProfile(needs, time.Now())
	profile.TransactionId = &transactionID
	profile.Id = firstProfileID + request.GetEvseId()

	// A profile replaces the one with its id. One with another id and the same
	// stackLevel is refused, so it takes both from the profile that the
	// transaction has.
	if running.profile != nil {
		earlier := running.profile.GetChargingProfile()
		profile.Id = earlier.GetId()
		profile.StackLevel = earlier.GetStackLevel()
	}

	next := new(command.SetChargingProfileRequest)
	next.StationId = stationID
	next.EvseId = request.GetEvseId()
	next.ChargingProfile = profile

	running.profile = next
	s.sendLater(running)

	return needsAccepted
}

// on returns the transaction that runs on an EVSE, or nil.
func (s *station) on(evseID int32) (string, *transaction) {
	for transactionID, running := range s.transactions {
		if running.evseID == evseID {
			return transactionID, running
		}
	}

	return "", nil
}

// allows reports whether the driver may use an energy transfer. Without a list
// of the driver only the ones that charge are allowed.
func (t *transaction) allows(mode types.EnergyTransferModeEnumType) bool {
	if t.modes == nil {
		return !isBidirectional(mode)
	}

	return slices.Contains(t.modes, mode)
}

// isBidirectional reports whether an energy transfer can discharge the EV.
func isBidirectional(mode types.EnergyTransferModeEnumType) bool {
	return slices.Contains(
		[]types.EnergyTransferModeEnumType{acBPT, acBPTDER, dcBPT, dcACDPBPT},
		mode,
	)
}

// newProfile returns the TxProfile for the charging needs: one schedule with
// one period, so it is never larger than maxScheduleTuples (K15.FR.07). An EV
// that can discharge gets a setpoint (Q03.FR.01), and one that only charges
// gets a limit (Q02.FR.01 and Q02.FR.02).
func newProfile(
	needs *types.ChargingNeedsType,
	now time.Time,
) *types.ChargingProfileType {
	start := timestamppb.New(now.Truncate(time.Second))
	unit, limit := largest(needs)

	period := new(types.ChargingSchedulePeriodType)
	period.Limit = &limit

	if isBidirectional(needs.GetRequestedEnergyTransfer()) {
		period.OperationMode = centralSetpoint
		period.Setpoint = &limit
	}

	schedule := new(types.ChargingScheduleType)
	schedule.Id = scheduleID
	schedule.ChargingRateUnit = unit
	schedule.ChargingSchedulePeriod = []*types.ChargingSchedulePeriodType{
		period,
	}

	profile := new(types.ChargingProfileType)
	profile.ChargingProfilePurpose = txProfile
	profile.ChargingSchedule = []*types.ChargingScheduleType{schedule}

	if needs.GetControlMode() == dynamicControl {
		profile.ChargingProfileKind = dynamic
		profile.DynUpdateTime = start
	} else {
		profile.ChargingProfileKind = absolute
		schedule.StartSchedule = start
	}

	return profile
}

// largest returns the largest current or power that the EV asks for.
func largest(
	needs *types.ChargingNeedsType,
) (types.ChargingRateUnitEnumType, string) {
	alternating := needs.GetAcChargingParameters()
	direct := needs.GetDcChargingParameters()

	switch {
	case isPositive(needs.GetV2XChargingParameters().GetMaxChargePower()):
		return watt, needs.GetV2XChargingParameters().GetMaxChargePower()
	case isPositive(alternating.GetEvMaxCurrent()):
		return ampere, alternating.GetEvMaxCurrent()
	case isPositive(direct.GetEvMaxPower()):
		return watt, direct.GetEvMaxPower()
	case isPositive(direct.GetEvMaxCurrent()):
		return ampere, direct.GetEvMaxCurrent()
	default:
		return watt, defaultPower
	}
}

// positive is the result of Sign for a number above zero.
const positive = 1

// isPositive reports whether text is a decimal above zero.
func isPositive(text string) bool {
	number, isNumber := new(big.Rat).SetString(text)

	return isNumber && number.Sign() == positive
}
