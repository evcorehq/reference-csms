package charging

import (
	"math/big"
	"strings"

	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/protobuf/proto"
)

// ended is the eventType of the last event of a transaction.
const ended = types.TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_ENDED

// resumed is the triggerReason of a transaction that goes on after a reset or a
// power loss.
const resumed = types.TriggerReasonEnumType_TRIGGER_REASON_ENUM_TYPE_TX_RESUMED

// SetLimit sets the limit that the station gets for its transaction: in the
// response to the next event of a transaction, once (E16.FR.02). It replaces a
// limit that still waits.
//
// It returns [ErrLimitNotSupported], and sets nothing, when the station did not
// report a part of the limit in TxCtrlr.SupportedLimits (E16.FR.12). Sessions
// knows that variable after a GetVariables for it through [Sessions.Invoke].
func (s *Sessions) SetLimit(
	stationID string,
	limit *types.TransactionLimitType,
) error {
	s.guard.Lock()
	defer s.guard.Unlock()

	kept := s.station(stationID)
	if !proto.Equal(kept.onlySupported(limit), limit) {
		return ErrLimitNotSupported
	}

	kept.limit = limit

	return nil
}

// ExpectPayment sets the limit of the transaction that idToken, the reference
// of a payment, starts on the station (C24.FR.02 and C25.FR.24). The station
// gets the parts of it that it supports (E16.FR.12).
func (s *Sessions) ExpectPayment(
	stationID, idToken string,
	limit *types.TransactionLimitType,
) {
	s.guard.Lock()
	defer s.guard.Unlock()

	s.station(stationID).payments[strings.ToLower(idToken)] = limit
}

// nextLimit returns the limit for the response to event, or nil. The limit of
// the operator goes before the one of the payment, and that before the balance
// of the prepaid card. It returns each limit once.
func (s *station) nextLimit(
	running *transaction,
	event *messages.TransactionEventRequest,
	driver *Driver,
) *types.TransactionLimitType {
	var limit *types.TransactionLimitType

	if driver != nil {
		if running.modes == nil {
			running.modes = driver.Modes
		}

		limit = s.driverLimit(
			running, strings.ToLower(event.GetIdToken().GetIdToken()), driver,
		)
	}

	if s.limit != nil {
		limit = s.limit
		s.limit = nil
	}

	return limit
}

// driverLimit returns the limit of the payment of an idToken, or the balance of
// the prepaid card, or nil.
func (s *station) driverLimit(
	running *transaction, idToken string, driver *Driver,
) *types.TransactionLimitType {
	if limit, isPayment := s.payments[idToken]; isPayment {
		delete(s.payments, idToken)

		return limit
	}

	if driver.Balance == "" || running.isPrepaid {
		return nil
	}

	running.isPrepaid = true
	limit := new(types.TransactionLimitType)
	limit.MaxCost = &driver.Balance

	return limit
}

// below returns the parts of limit that are lower than the ones that the event
// reports, or that it does not report (E16.FR.08). It returns nil when none is
// left.
func below(
	limit, reported *types.TransactionLimitType,
) *types.TransactionLimitType {
	if limit == nil || reported == nil {
		return limit
	}

	left := new(types.TransactionLimitType)
	left.MaxCost = lower(limit.MaxCost, reported.MaxCost, isWithin)
	left.MaxEnergy = lower(limit.MaxEnergy, reported.MaxEnergy, isWithin)
	left.MaxTime = lower(limit.MaxTime, reported.MaxTime, isAtMost)
	left.MaxSoC = lower(limit.MaxSoC, reported.MaxSoC, isAtMost)

	if proto.Equal(left, new(types.TransactionLimitType)) {
		return nil
	}

	return left
}

// lower returns limit, or nil when reported is within it already.
func lower[Value any](
	limit, reported *Value,
	within func(value, bound *Value) bool,
) *Value {
	if limit == nil || within(reported, limit) {
		return nil
	}

	return limit
}

// isAtMost reports whether value is lower than or equal to bound. A value that
// is nil is not.
func isAtMost(value, bound *int32) bool {
	return value != nil && *value <= *bound
}

// above is the result of Cmp for a larger number.
const above = 1

// isWithin reports whether the decimal value is lower than or equal to bound.
// A value that is nil or no decimal is not.
func isWithin(value, bound *string) bool {
	if value == nil || bound == nil {
		return false
	}

	number, isNumber := new(big.Rat).SetString(*value)
	limit, isLimit := new(big.Rat).SetString(*bound)

	return isNumber && isLimit && number.Cmp(limit) != above
}
