package charging

import (
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
)

// Schedule reports whether the schedule of an EV stays within the charging
// profile of its transaction (K15.FR.11 and K15.FR.12). When it does not,
// Sessions sends the charging profile again (K15.FR.13).
//
// The rule does not apply to a dynamic charging profile (K17.FR.11), nor to a
// transaction without one. Two schedules with another chargingRateUnit cannot
// be compared, and stay within each other.
func (s *Sessions) Schedule(
	stationID string,
	request *messages.NotifyEVChargingScheduleRequest,
) bool {
	s.guard.Lock()
	defer s.guard.Unlock()

	_, running := s.station(stationID).on(request.GetEvseId())
	if running == nil || running.profile == nil {
		return true
	}

	profile := running.profile.GetChargingProfile()
	if profile.GetChargingProfileKind() == dynamic {
		return true
	}

	given := selected(profile, request.GetSelectedChargingScheduleId())
	if fits(request.GetChargingSchedule(), given) {
		return true
	}

	s.sendLater(running.profile)

	return false
}

// selected returns the schedule of profile with the id that the EV selected, or
// the first one.
func selected(
	profile *types.ChargingProfileType,
	scheduleID int32,
) *types.ChargingScheduleType {
	schedules := profile.GetChargingSchedule()

	for _, schedule := range schedules {
		if schedule.GetId() == scheduleID {
			return schedule
		}
	}

	for _, first := range schedules {
		return first
	}

	return nil
}

// fits reports whether each limit of schedule is within the limit that given
// has at that moment.
func fits(schedule, given *types.ChargingScheduleType) bool {
	if schedule.GetChargingRateUnit() != given.GetChargingRateUnit() {
		return true
	}

	for _, period := range schedule.GetChargingSchedulePeriod() {
		limit := limitAt(given, period.GetStartPeriod())
		if isAbove(period, limit) {
			return false
		}
	}

	return true
}

// isAbove reports whether the period has a limit above bound.
func isAbove(period *types.ChargingSchedulePeriodType, bound *string) bool {
	hasLimit := period.Limit != nil && bound != nil
	limit := period.GetLimit()

	return hasLimit && !isWithin(&limit, bound)
}

// limitAt returns the limit of schedule at a number of seconds from its start,
// or nil.
func limitAt(schedule *types.ChargingScheduleType, seconds int32) *string {
	var limit *string

	for _, period := range schedule.GetChargingSchedulePeriod() {
		if period.GetStartPeriod() <= seconds {
			limit = period.Limit
		}
	}

	return limit
}
