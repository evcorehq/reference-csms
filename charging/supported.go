package charging

import (
	"errors"
	"strings"

	"github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/protobuf/proto"
)

// ErrLimitNotSupported says that the station did not report a limit in the
// variable SupportedLimits of its TxCtrlr. The CSMS must not send that limit
// (E16.FR.12).
var ErrLimitNotSupported = errors.New(
	"the station did not report this limit in TxCtrlr.SupportedLimits",
)

// The variable that holds the limits of a station (Part 2, section 2.7.12).
const (
	limitsComponent = "TxCtrlr"
	limitsVariable  = "SupportedLimits"
)

// The members of SupportedLimits, in lower case.
const (
	memberCost   = "maxcost"
	memberEnergy = "maxenergy"
	memberTime   = "maxtime"
	memberSoC    = "maxsoc"
)

const (
	variableAccepted = types.
				GetVariableStatusEnumType_GET_VARIABLE_STATUS_ENUM_TYPE_ACCEPTED
	attributeActual = types.
			AttributeEnumType_ATTRIBUTE_ENUM_TYPE_ACTUAL
	attributeAbsent = types.
			AttributeEnumType_ATTRIBUTE_ENUM_TYPE_UNSPECIFIED
)

// learnLimits keeps the limits that the station supports, when the answer has
// them.
func (s *Sessions) learnLimits(
	request *command.GetVariablesRequest,
	response *command.GetVariablesResponse,
) {
	s.guard.Lock()
	defer s.guard.Unlock()

	for _, result := range response.GetGetVariableResult() {
		if isSupportedLimits(result) {
			s.station(request.GetStationId()).supported = membersOf(result)
		}
	}
}

// membersOf returns the members of a MemberList, in lower case. A station
// without the variable supports no limit.
func membersOf(result *types.GetVariableResultType) map[string]bool {
	members := map[string]bool{}

	if result.GetAttributeStatus() != variableAccepted {
		return members
	}

	for member := range strings.SplitSeq(result.GetAttributeValue(), ",") {
		members[strings.ToLower(strings.TrimSpace(member))] = true
	}

	return members
}

// isSupportedLimits reports whether result is about the actual value of
// SupportedLimits. The names are case insensitive in both types (Part 2,
// ComponentType and VariableType).
func isSupportedLimits(result *types.GetVariableResultType) bool {
	attribute := result.GetAttributeType()

	return strings.EqualFold(
		result.GetComponent().GetName(), limitsComponent,
	) && strings.EqualFold(
		result.GetVariable().GetName(), limitsVariable,
	) && (attribute == attributeActual || attribute == attributeAbsent)
}

// onlySupported returns the parts of limit that the station supports, or nil
// when none is left (E16.FR.12).
func (s *station) onlySupported(
	limit *types.TransactionLimitType,
) *types.TransactionLimitType {
	if limit == nil {
		return nil
	}

	left := new(types.TransactionLimitType)

	if s.supported[memberCost] {
		left.MaxCost = limit.MaxCost
	}

	if s.supported[memberEnergy] {
		left.MaxEnergy = limit.MaxEnergy
	}

	if s.supported[memberTime] {
		left.MaxTime = limit.MaxTime
	}

	if s.supported[memberSoC] {
		left.MaxSoC = limit.MaxSoC
	}

	if proto.Equal(left, new(types.TransactionLimitType)) {
		return nil
	}

	return left
}
