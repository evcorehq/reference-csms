//go:build !unit && !integration

package charging_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	command201 "github.com/evcorehq/ocppapi/ocpp201/command"
	types201 "github.com/evcorehq/ocppapi/ocpp201/types"
	"github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/charging"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

const (
	stationID     = "CS001"
	transactionID = "TX-1"
	card          = "CARD-1"
	evseID        = 1
	timeout       = 5 * time.Second
	paid          = "50"
	low           = "6000"
	high          = "10000"
	profileID     = 7
	costOnly      = "maxCost"
	balance       = "20"
)

const (
	started = types.TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_STARTED
	updated = types.TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_UPDATED
	ended   = types.TransactionEventEnumType_TRANSACTION_EVENT_ENUM_TYPE_ENDED

	threePhase = types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_AC_THREE_PHASE
	acBPT      = types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_AC_BPT

	needsAccepted  = types.NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_ACCEPTED
	needsRejected  = types.NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_REJECTED
	needsNoProfile = types.NotifyEVChargingNeedsStatusEnumType_NOTIFY_EV_CHARGING_NEEDS_STATUS_ENUM_TYPE_NO_CHARGING_PROFILE

	variableAccepted = types.GetVariableStatusEnumType_GET_VARIABLE_STATUS_ENUM_TYPE_ACCEPTED
	variableUnknown  = types.GetVariableStatusEnumType_GET_VARIABLE_STATUS_ENUM_TYPE_UNKNOWN_VARIABLE

	accepted = types.ChargingProfileStatusEnumType_CHARGING_PROFILE_STATUS_ENUM_TYPE_ACCEPTED
	rejected = types.ChargingProfileStatusEnumType_CHARGING_PROFILE_STATUS_ENUM_TYPE_REJECTED

	txProfile = types.ChargingProfilePurposeEnumType_CHARGING_PROFILE_PURPOSE_ENUM_TYPE_TX_PROFILE
	dynamic   = types.ChargingProfileKindEnumType_CHARGING_PROFILE_KIND_ENUM_TYPE_DYNAMIC
	absolute  = types.ChargingProfileKindEnumType_CHARGING_PROFILE_KIND_ENUM_TYPE_ABSOLUTE

	scheduled      = types.ControlModeEnumType_CONTROL_MODE_ENUM_TYPE_SCHEDULED_CONTROL
	dynamicControl = types.ControlModeEnumType_CONTROL_MODE_ENUM_TYPE_DYNAMIC_CONTROL
	setpointMode   = types.OperationModeEnumType_OPERATION_MODE_ENUM_TYPE_CENTRAL_SETPOINT
	watt           = types.ChargingRateUnitEnumType_CHARGING_RATE_UNIT_ENUM_TYPE_W
	ampere         = types.ChargingRateUnitEnumType_CHARGING_RATE_UNIT_ENUM_TYPE_A
)

var errEngine = errors.New("engine down")

// engine is the engine of the tests. It answers each command with answer, and
// keeps the charging profiles.
type engine struct {
	answer    proto.Message
	err       error
	profiles  chan *command.SetChargingProfileRequest
	variables []*types.GetVariableResultType
}

func newEngine() *engine {
	return &engine{
		answer:   &command.SetChargingProfileResponse{Status: accepted},
		err:      nil,
		profiles: make(chan *command.SetChargingProfileRequest, 8),
		variables: []*types.GetVariableResultType{
			supportedLimits("maxCost,maxEnergy,maxTime,maxSoC"),
		},
	}
}

// supportedLimits is the answer of a station that supports members.
func supportedLimits(members string) *types.GetVariableResultType {
	return &types.GetVariableResultType{
		AttributeStatus: variableAccepted,
		AttributeValue:  &members,
		Component:       &types.ComponentType{Name: "TxCtrlr"},
		Variable:        &types.VariableType{Name: "SupportedLimits"},
	}
}

// readLimits reads the variables of the station name through sessions, as an
// operator does.
func readLimits(t *testing.T, sessions *charging.Sessions, name string) {
	t.Helper()

	err := sessions.Invoke(
		t.Context(),
		command.CommandService_GetVariables_FullMethodName,
		&command.GetVariablesRequest{StationId: name},
		new(command.GetVariablesResponse),
	)
	if err != nil {
		t.Fatalf("GetVariables = %v; want no error", err)
	}
}

// setLimit sets a limit that the station supports.
func setLimit(
	t *testing.T,
	sessions *charging.Sessions,
	name string,
	limit *types.TransactionLimitType,
) {
	t.Helper()

	err := sessions.SetLimit(name, limit)
	if err != nil {
		t.Errorf("SetLimit(%s) = %v; want no error", name, err)
	}
}

func (e *engine) Invoke(
	_ context.Context, _ string, request, response any, _ ...grpc.CallOption,
) error {
	profile, isProfile := request.(*command.SetChargingProfileRequest)
	if isProfile {
		e.profiles <- profile
	}

	if e.err != nil {
		return e.err
	}

	variables, isVariables := response.(*command.GetVariablesResponse)
	if isVariables {
		variables.GetVariableResult = e.variables

		return nil
	}

	target, isMessage := response.(proto.Message)
	if !isMessage {
		return errEngine
	}

	encoded, err := proto.Marshal(e.answer)
	if err != nil {
		return err //nolint:wrapcheck // a fake
	}

	return proto.Unmarshal(encoded, target) //nolint:wrapcheck // a fake
}

//nolint:ireturn // the interface of gRPC
func (*engine) NewStream(
	context.Context, *grpc.StreamDesc, string, ...grpc.CallOption,
) (grpc.ClientStream, error) {
	return nil, errEngine
}

// run runs sessions until the test ends, and returns its reports.
func run(t *testing.T, sessions *charging.Sessions) <-chan error {
	t.Helper()

	reports := make(chan error, 8)
	ctx, cancel := context.WithCancel(t.Context())

	var running sync.WaitGroup

	running.Go(func() {
		sessions.Run(ctx, func(_ string, err error) { reports <- err })
	})
	t.Cleanup(func() {
		cancel()
		running.Wait()
	})

	return reports
}

// receive returns the next value of a channel.
//
//nolint:ireturn // a type parameter
func receive[Value any](t *testing.T, values <-chan Value) Value {
	t.Helper()

	select {
	case value := <-values:
		return value
	case <-time.After(timeout):
		t.Fatal("nothing came")

		panic("unreachable")
	}
}

func event(
	kind types.TransactionEventEnumType,
	reported *types.TransactionLimitType,
) *messages.TransactionEventRequest {
	request := new(messages.TransactionEventRequest)
	request.EventType = kind
	request.IdToken = &types.IdTokenType{IdToken: card, Type: "ISO14443"}
	request.Evse = &types.EVSEType{Id: evseID}
	request.TransactionInfo = &types.TransactionType{
		TransactionId: transactionID, TransactionLimit: reported,
	}

	return request
}

func energy(text string) *types.TransactionLimitType {
	return &types.TransactionLimitType{MaxEnergy: &text}
}

func cost(text string) *types.TransactionLimitType {
	return &types.TransactionLimitType{MaxCost: &text}
}

// The station gets a limit of the operator once, in the next response
// (E16.FR.02), and not when it reports a lower or equal one (E16.FR.08).
func TestEvent_OperatorLimit(t *testing.T) {
	t.Parallel()

	sessions := charging.New(newEngine())
	readLimits(t, sessions, stationID)
	setLimit(t, sessions, "cs001", energy(high))

	limit, isCostLimited := sessions.Event(stationID, event(started, nil), nil)
	if limit.GetMaxEnergy() != high || isCostLimited {
		t.Errorf("first limit = %v, %v; want maxEnergy %s",
			limit, isCostLimited, high)
	}

	limit, _ = sessions.Event(stationID, event(updated, energy(high)), nil)
	if limit != nil {
		t.Errorf("second limit = %v; want none", limit)
	}

	setLimit(t, sessions, stationID, energy(high))

	limit, _ = sessions.Event(stationID, event(updated, energy(low)), nil)
	if limit != nil {
		t.Errorf("limit above the reported one = %v; want none", limit)
	}
}

// Only the parts that lower the reported limit are sent.
func TestEvent_PartsOfALimit(t *testing.T) {
	t.Parallel()

	short, long := int32(60), int32(120)
	small, large := "5", paid

	sessions := charging.New(newEngine())
	readLimits(t, sessions, stationID)
	setLimit(t, sessions, stationID, &types.TransactionLimitType{
		MaxCost: &small, MaxEnergy: &large, MaxTime: &short, MaxSoC: &long,
	})

	limit, isCostLimited := sessions.Event(
		stationID,
		event(updated, &types.TransactionLimitType{
			MaxCost: &large, MaxEnergy: &small, MaxTime: &long, MaxSoC: &short,
		}),
		nil,
	)
	if limit.GetMaxCost() != small || limit.MaxEnergy != nil ||
		limit.GetMaxTime() != short || limit.MaxSoC != nil || !isCostLimited {
		t.Errorf("limit = %v; want maxCost %s and maxTime %d",
			limit, small, short)
	}
}

// A limit that the station did not report goes to no station (E16.FR.12): not
// before it reports one, not when it has no such variable, and not when the
// variable has other limits. The last report counts.
func TestEvent_LimitNotSupported(t *testing.T) {
	t.Parallel()

	driver := &charging.Driver{Balance: balance, Modes: nil}
	unknown := supportedLimits(costOnly)
	unknown.AttributeStatus = variableUnknown

	other := supportedLimits(costOnly)
	other.Variable.Name = "MaxEnergyOnInvalidId"

	eng := newEngine()
	sessions := charging.New(eng)

	for name, results := range map[string][]*types.GetVariableResultType{
		"no report":       nil,
		"no variable":     {supportedLimits(costOnly), unknown},
		"empty":           {supportedLimits("")},
		"other limits":    {supportedLimits("maxEnergy, maxTime, maxSoC")},
		"other variables": {supportedLimits(""), other},
	} {
		eng.variables = results

		readLimits(t, sessions, stationID)

		err := sessions.SetLimit(stationID, cost(paid))
		if !errors.Is(err, charging.ErrLimitNotSupported) {
			t.Errorf("%s: SetLimit = %v; want %v",
				name, err, charging.ErrLimitNotSupported)
		}

		limit, isCostLimited := sessions.Event(
			stationID, event(started, nil), driver,
		)
		if limit != nil || isCostLimited {
			t.Errorf("%s: limit = %v, %v; want none",
				name, limit, isCostLimited)
		}

		_, _ = sessions.Event(stationID, event(ended, nil), driver)
	}
}

// The station gets the parts of a payment limit that it supports. The names in
// its report are case insensitive.
func TestEvent_PaymentLimitPartlySupported(t *testing.T) {
	t.Parallel()

	eng := newEngine()
	eng.variables = []*types.GetVariableResultType{
		supportedLimits(" MaxEnergy ,maxSoC"),
	}

	sessions := charging.New(eng)
	readLimits(t, sessions, "cs001")

	limit := energy(high)
	limit.MaxCost = cost(paid).MaxCost
	sessions.ExpectPayment(stationID, card, limit)

	got, isCostLimited := sessions.Event(
		stationID, event(started, nil), new(charging.Driver),
	)
	if got.GetMaxEnergy() != high || got.MaxCost != nil || isCostLimited {
		t.Errorf("limit = %v, %v; want maxEnergy %s only",
			got, isCostLimited, high)
	}
}

// The balance of a prepaid card is the maxCost, one time (C17.FR.03). The limit
// of a payment is for its own idToken only.
func TestEvent_PrepaidAndPayment(t *testing.T) {
	t.Parallel()

	driver := &charging.Driver{Balance: balance, Modes: nil}
	sessions := charging.New(newEngine())
	readLimits(t, sessions, stationID)

	limit, isCostLimited := sessions.Event(
		stationID, event(started, nil), driver,
	)
	if limit.GetMaxCost() != balance || !isCostLimited {
		t.Errorf("prepaid limit = %v; want maxCost %s", limit, balance)
	}

	limit, isCostLimited = sessions.Event(
		stationID, event(updated, nil), driver,
	)
	if limit != nil || !isCostLimited {
		t.Errorf("limit = %v, %v; want none, and a cost limit",
			limit, isCostLimited)
	}

	_, _ = sessions.Event(stationID, event(ended, nil), driver)

	sessions.ExpectPayment(stationID, "card-1", cost(paid))
	sessions.ExpectPayment(stationID, "other", cost("10"))

	limit, _ = sessions.Event(
		stationID, event(started, nil), new(charging.Driver),
	)
	if limit.GetMaxCost() != paid {
		t.Errorf("payment limit = %v; want maxCost 50", limit)
	}
}

func needs(
	mode types.EnergyTransferModeEnumType,
	control types.ControlModeEnumType,
) *messages.NotifyEVChargingNeedsRequest {
	power := high
	request := new(messages.NotifyEVChargingNeedsRequest)
	request.EvseId = evseID
	request.ChargingNeeds = &types.ChargingNeedsType{
		RequestedEnergyTransfer: mode,
		ControlMode:             control,
		V2XChargingParameters: &types.V2XChargingParametersType{
			MaxChargePower: &power,
		},
	}

	return request
}

// wantNeeds sends the needs of an EV and checks the answer.
func wantNeeds(
	t *testing.T,
	sessions *charging.Sessions,
	request *messages.NotifyEVChargingNeedsRequest,
	want types.NotifyEVChargingNeedsStatusEnumType,
) {
	t.Helper()

	got := sessions.Needs(stationID, request)
	if got != want {
		t.Errorf("Needs(%v) = %v; want %v", request, got, want)
	}
}

func evSchedule(limit string) *messages.NotifyEVChargingScheduleRequest {
	return &messages.NotifyEVChargingScheduleRequest{
		EvseId: evseID,
		ChargingSchedule: &types.ChargingScheduleType{
			ChargingRateUnit: watt,
			ChargingSchedulePeriod: []*types.ChargingSchedulePeriodType{
				{StartPeriod: 0, Limit: &limit},
			},
		},
	}
}

// An EV gets a TxProfile for its needs (K15.FR.07). A schedule above it is
// Rejected, and the profile goes out again (K15.FR.12 and K15.FR.13).
func TestNeeds_Scheduled(t *testing.T) {
	t.Parallel()

	server := newEngine()
	sessions := charging.New(server)
	reports := run(t, sessions)

	wantNeeds(t, sessions, needs(threePhase, scheduled), needsRejected)

	_, _ = sessions.Event(stationID, event(started, nil), nil)

	wantNeeds(t, sessions, needs(threePhase, scheduled), needsAccepted)

	sent := receive(t, server.profiles)

	checkScheduled(t, sent)

	err := receive(t, reports)
	if err != nil {
		t.Errorf("report = %v; want nil", err)
	}

	if !sessions.Schedule(stationID, evSchedule(high)) {
		t.Error("a schedule within the limit is not accepted")
	}

	if sessions.Schedule(stationID, evSchedule("10001")) {
		t.Error("a schedule above the limit is accepted")
	}

	again := receive(t, server.profiles)
	if again.GetChargingProfile().GetId() !=
		sent.GetChargingProfile().GetId() {
		t.Errorf("second profile = %v; want the first one again", again)
	}
}

// checkScheduled checks the profile for the needs of an EV in scheduled
// control.
func checkScheduled(t *testing.T, sent *command.SetChargingProfileRequest) {
	t.Helper()

	profile := sent.GetChargingProfile()
	period := profile.GetChargingSchedule()[0].GetChargingSchedulePeriod()[0]

	if sent.GetEvseId() != evseID ||
		profile.GetTransactionId() != transactionID ||
		profile.GetChargingProfilePurpose() != txProfile ||
		profile.GetChargingProfileKind() != absolute ||
		profile.GetChargingSchedule()[0].GetStartSchedule() == nil ||
		period.GetLimit() != high ||
		period.Setpoint != nil {
		t.Errorf("profile = %v", sent)
	}
}

// A driver who may discharge gets a setpoint in a dynamic profile (K19.FR.07
// and Q03.FR.01), and its values can be pulled (K28.FR.07).
func TestNeeds_Dynamic(t *testing.T) {
	t.Parallel()

	server := newEngine()
	sessions := charging.New(server)
	reports := run(t, sessions)
	driver := &charging.Driver{
		Balance: "", Modes: []types.EnergyTransferModeEnumType{acBPT},
	}

	_, _ = sessions.Event(stationID, event(started, nil), driver)

	wantNeeds(t, sessions, needs(threePhase, dynamicControl), needsRejected)

	wantNeeds(t, sessions, needs(acBPT, dynamicControl), needsAccepted)

	profile := receive(t, server.profiles).GetChargingProfile()
	period := profile.GetChargingSchedule()[0].GetChargingSchedulePeriod()[0]

	if profile.GetChargingProfileKind() != dynamic ||
		profile.GetDynUpdateTime() == nil ||
		period.GetSetpoint() != high ||
		period.GetOperationMode() != setpointMode {
		t.Errorf("profile = %v", profile)
	}

	_ = receive(t, reports)

	values, isKnown := sessions.Dynamic(stationID, profile.GetId())
	if !isKnown || values.GetSetpoint() != high {
		t.Errorf("Dynamic = %v, %v; want the setpoint", values, isKnown)
	}

	// K17.FR.12 is not applicable in the dynamic control mode.
	if !sessions.Schedule(stationID, evSchedule("99999")) {
		t.Error("a schedule in dynamic control is not accepted")
	}
}

// An EVSE has one transaction. When an earlier one ended without an event, the
// needs are for the new one.
func TestNeeds_AfterALostTransaction(t *testing.T) {
	t.Parallel()

	server := newEngine()
	sessions := charging.New(server)
	_ = run(t, sessions)

	lost := event(started, nil)
	lost.TransactionInfo.TransactionId = "TX-0"

	_, _ = sessions.Event(stationID, lost, nil)
	_, _ = sessions.Event(stationID, event(started, nil), nil)

	wantNeeds(t, sessions, needs(threePhase, scheduled), needsAccepted)
	checkScheduled(t, receive(t, server.profiles))
}

// Without a list of the driver a bidirectional transfer is Rejected
// (Q01.FR.04). When the operator turns the profiles off the answer is
// NoChargingProfile with a control mode of ISO 15118-20 (K18.FR.04 and
// K19.FR.04) and Rejected otherwise
// (K15.FR.04).
func TestNeeds_Refused(t *testing.T) {
	t.Parallel()

	sessions := charging.New(newEngine())
	_, _ = sessions.Event(stationID, event(started, nil), nil)

	wantNeeds(t, sessions, needs(acBPT, scheduled), needsRejected)

	sessions.ProvideProfiles(stationID, false)

	for control, want := range map[types.ControlModeEnumType]types.
		NotifyEVChargingNeedsStatusEnumType{
		dynamicControl: needsNoProfile, scheduled: needsNoProfile,
		types.ControlModeEnumType_CONTROL_MODE_ENUM_TYPE_UNSPECIFIED: needsRejected,
	} {
		wantNeeds(t, sessions, needs(threePhase, control), want)
	}
}

// The limit is the largest current or power that the EV asks for.
func TestNeeds_Limits(t *testing.T) {
	t.Parallel()

	const current = "125"

	power, none := "50000", "0"

	for name, test := range map[string]struct {
		needs *types.ChargingNeedsType
		limit string
		unit  types.ChargingRateUnitEnumType
	}{
		"AC": {&types.ChargingNeedsType{
			AcChargingParameters: &types.ACChargingParametersType{
				EvMaxCurrent: "16",
			},
		}, "16", ampere},
		"DC power": {&types.ChargingNeedsType{
			DcChargingParameters: &types.DCChargingParametersType{
				EvMaxCurrent: current, EvMaxPower: &power,
			},
		}, power, watt},
		"DC current": {&types.ChargingNeedsType{
			DcChargingParameters: &types.DCChargingParametersType{
				EvMaxCurrent: current, EvMaxPower: &none,
			},
		}, current, ampere},
		"none": {new(types.ChargingNeedsType), "11000", watt},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := newEngine()
			sessions := charging.New(server)
			_ = run(t, sessions)
			_, _ = sessions.Event(stationID, event(started, nil), nil)

			test.needs.RequestedEnergyTransfer = threePhase
			sessions.Needs(stationID, &messages.NotifyEVChargingNeedsRequest{
				EvseId: evseID, ChargingNeeds: test.needs,
			})

			schedule := receive(t, server.profiles).GetChargingProfile().
				GetChargingSchedule()[0]
			limit := schedule.GetChargingSchedulePeriod()[0].GetLimit()

			if schedule.GetChargingRateUnit() != test.unit ||
				limit != test.limit {
				t.Errorf("limit = %s %v; want %s %v", limit,
					schedule.GetChargingRateUnit(), test.limit, test.unit)
			}
		})
	}
}

// operatorProfile returns a charging profile that the operator sends.
func operatorProfile(
	kind types.ChargingProfileKindEnumType,
) *command.SetChargingProfileRequest {
	started, limit := transactionID, low

	return &command.SetChargingProfileRequest{
		StationId: stationID,
		EvseId:    evseID,
		ChargingProfile: &types.ChargingProfileType{
			Id:                     profileID,
			StackLevel:             2,
			ChargingProfilePurpose: txProfile,
			ChargingProfileKind:    kind,
			TransactionId:          &started,
			ChargingSchedule: []*types.ChargingScheduleType{{
				Id: 3, ChargingRateUnit: watt,
				ChargingSchedulePeriod: []*types.ChargingSchedulePeriodType{
					{StartPeriod: 0, Limit: &limit},
				},
			}},
		},
	}
}

// A profile of the operator goes out again when the station resumes the
// transaction (E17.FR.15), and the next one for the EV replaces it.
func TestLearn_Profile(t *testing.T) {
	t.Parallel()

	server := newEngine()
	sessions := charging.New(server)
	_ = run(t, sessions)
	_, _ = sessions.Event(stationID, event(started, nil), nil)

	_, err := command.NewCommandServiceClient(sessions).
		SetChargingProfile(t.Context(), operatorProfile(absolute))
	if err != nil {
		t.Fatal(err)
	}

	_ = receive(t, server.profiles)

	resumed := event(updated, nil)
	resumed.TriggerReason = types.
		TriggerReasonEnumType_TRIGGER_REASON_ENUM_TYPE_TX_RESUMED
	_, _ = sessions.Event(stationID, resumed, nil)

	if got := receive(t, server.profiles); !proto.Equal(
		got, operatorProfile(absolute),
	) {
		t.Errorf("profile after TxResumed = %v; want the same", got)
	}

	sessions.Needs(stationID, needs(threePhase, scheduled))

	next := receive(t, server.profiles).GetChargingProfile()
	if next.GetId() != profileID || next.GetStackLevel() != 2 {
		t.Errorf("next profile = %v; want the id and the stackLevel of the "+
			"one it replaces", next)
	}
}

// The values of a dynamic profile follow UpdateDynamicSchedule, and end with
// ClearChargingProfile (K28.FR.07 and K28.FR.12).
func TestLearn_Dynamic(t *testing.T) {
	t.Parallel()

	server := newEngine()
	sessions := charging.New(server)
	commands := command.NewCommandServiceClient(sessions)
	number := int32(profileID)
	limit := high

	_, _ = commands.SetChargingProfile(t.Context(), operatorProfile(dynamic))

	values, _ := sessions.Dynamic(stationID, profileID)
	if values.GetLimit() != low {
		t.Errorf("values = %v; want the limit %s", values, low)
	}

	server.answer = &command.UpdateDynamicScheduleResponse{Status: accepted}
	_, _ = commands.UpdateDynamicSchedule(
		t.Context(), &command.UpdateDynamicScheduleRequest{
			StationId: stationID, ChargingProfileId: profileID,
			ScheduleUpdate: &types.ChargingScheduleUpdateType{Limit: &limit},
		},
	)

	values, _ = sessions.Dynamic(stationID, profileID)
	if values.GetLimit() != high {
		t.Errorf("values = %v; want the limit %s", values, high)
	}

	server.answer = &command.ClearChargingProfileResponse{
		Status: types.ClearChargingProfileStatusEnumType_CLEAR_CHARGING_PROFILE_STATUS_ENUM_TYPE_ACCEPTED,
	}
	_, _ = commands.ClearChargingProfile(
		t.Context(), &command.ClearChargingProfileRequest{
			StationId: stationID, ChargingProfileId: &number,
		},
	)

	if _, isKnown := sessions.Dynamic(stationID, profileID); isKnown {
		t.Error("a cleared profile is still known")
	}
}

// The station accepts a new list of energy transfers for a transaction
// (Q02.FR.05).
func TestLearn_Modes(t *testing.T) {
	t.Parallel()

	server := newEngine()
	server.answer = &command.NotifyAllowedEnergyTransferResponse{
		Status: types.NotifyAllowedEnergyTransferStatusEnumType_NOTIFY_ALLOWED_ENERGY_TRANSFER_STATUS_ENUM_TYPE_ACCEPTED,
	}
	sessions := charging.New(server)
	_, _ = sessions.Event(stationID, event(started, nil), nil)

	_, _ = command.NewCommandServiceClient(sessions).
		NotifyAllowedEnergyTransfer(
			t.Context(), &command.NotifyAllowedEnergyTransferRequest{
				StationId: stationID, TransactionId: transactionID,
				AllowedEnergyTransfer: []types.EnergyTransferModeEnumType{
					acBPT,
				},
			},
		)

	wantNeeds(t, sessions, needs(acBPT, scheduled), needsAccepted)
}

// Run reports a station that refuses a profile and an engine that fails, and a
// refused command changes nothing.
func TestRun_Failures(t *testing.T) {
	t.Parallel()

	server := newEngine()
	server.answer = &command.SetChargingProfileResponse{Status: rejected}
	sessions := charging.New(server)
	reports := run(t, sessions)
	_, _ = sessions.Event(stationID, event(started, nil), nil)

	sessions.Needs(stationID, needs(threePhase, dynamicControl))

	if receive(t, reports) == nil {
		t.Error("a rejected profile is reported as accepted")
	}

	profile := receive(t, server.profiles).GetChargingProfile()
	if _, isKnown := sessions.Dynamic(stationID, profile.GetId()); isKnown {
		t.Error("a rejected profile is known")
	}

	failing := newEngine()
	failing.err = errEngine
	sessions = charging.New(failing)
	reports = run(t, sessions)
	_, _ = sessions.Event(stationID, event(started, nil), nil)
	sessions.Needs(stationID, needs(threePhase, scheduled))

	err := receive(t, reports)
	if !errors.Is(err, errEngine) {
		t.Errorf("report = %v; want %v", err, errEngine)
	}

	_, err = sessions.NewStream(t.Context(), nil, "")
	if !errors.Is(err, errEngine) {
		t.Errorf("NewStream = %v; want %v", err, errEngine)
	}
}

// The Sessions serves the events of many transactions at once.
func TestSessions_Concurrent(t *testing.T) {
	t.Parallel()

	const stations = 16

	sessions := charging.New(newEngine())
	limits := make([]string, stations)

	var running sync.WaitGroup

	for index := range stations {
		running.Go(func() {
			name := stationID + strconv.Itoa(index)
			readLimits(t, sessions, name)
			setLimit(t, sessions, name, energy(high))
			limit, _ := sessions.Event(name, event(started, nil), nil)
			limits[index] = limit.GetMaxEnergy()
			_, _ = sessions.Dynamic(name, profileID)
		})
	}

	running.Wait()

	if slices.ContainsFunc(limits, func(got string) bool {
		return got != high
	}) {
		t.Errorf("limits = %v; want %s for each station", limits, high)
	}
}

// engine201 is the engine of a station of OCPP 2.0.1. It keeps the charging
// profiles, and answers each command with Accepted or Rejected.
type engine201 struct {
	engine

	profiles chan *command201.SetChargingProfileRequest
	refuses  bool
}

func newEngine201() *engine201 {
	return &engine201{
		engine:   *newEngine(),
		profiles: make(chan *command201.SetChargingProfileRequest, 8),
		refuses:  false,
	}
}

func (e *engine201) Invoke(
	_ context.Context, _ string, request, response any, _ ...grpc.CallOption,
) error {
	switch answer := response.(type) {
	case *command201.SetChargingProfileResponse:
		profile, isProfile := request.(*command201.SetChargingProfileRequest)
		if isProfile {
			e.profiles <- profile
		}

		answer.Status = types201.ChargingProfileStatusEnumType_CHARGING_PROFILE_STATUS_ENUM_TYPE_ACCEPTED
		if e.refuses {
			answer.Status = types201.ChargingProfileStatusEnumType_CHARGING_PROFILE_STATUS_ENUM_TYPE_REJECTED
		}
	case *command201.ClearChargingProfileResponse:
		answer.Status = types201.ClearChargingProfileStatusEnumType_CLEAR_CHARGING_PROFILE_STATUS_ENUM_TYPE_ACCEPTED
	default:
		return errEngine
	}

	return nil
}

// A station of OCPP 2.0.1 gets the charging profile for the needs of an EV
// (K15.FR.07), and gets it again after a schedule above it (K15.FR.13), in the
// messages of its version.
func TestEvent201(t *testing.T) {
	t.Parallel()

	server := newEngine201()
	sessions := charging.New(server)
	reports := run(t, sessions)

	wantNeeds(t, sessions, evNeeds201(), needsRejected)
	sessions.Event201(stationID, event(started, nil))
	wantNeeds(t, sessions, evNeeds201(), needsAccepted)

	sent := receive(t, server.profiles)

	profile := sent.GetChargingProfile()
	if sent.GetStationId() != stationID || sent.GetEvseId() != evseID ||
		profile.GetTransactionId() != transactionID ||
		len(profile.GetChargingSchedule()) != 1 ||
		profile.GetChargingSchedule()[0].GetChargingSchedulePeriod()[0].
			GetLimit() != high {
		t.Errorf("profile = %v; want a limit of %s W", sent, high)
	}

	err := receive(t, reports)
	if err != nil {
		t.Errorf("report = %v; want no error", err)
	}

	if !sessions.Schedule(stationID, evSchedule(low)) ||
		sessions.Schedule(stationID, evSchedule("10001")) {
		t.Error("only the schedule within the profile is good")
	}

	if again := receive(t, server.profiles); !proto.Equal(again, sent) {
		t.Errorf("profile after a schedule above it = %v; want the same",
			again)
	}

	sessions.Event201(stationID, event(ended, nil))
	wantNeeds(t, sessions, evNeeds201(), needsRejected)
}

// evNeeds201 returns the needs of an EV with ISO 15118-2.
func evNeeds201() *messages.NotifyEVChargingNeedsRequest {
	power := high
	request := new(messages.NotifyEVChargingNeedsRequest)
	request.EvseId = evseID
	request.ChargingNeeds = &types.ChargingNeedsType{
		RequestedEnergyTransfer: types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_DC,
		DcChargingParameters: &types.DCChargingParametersType{
			EvMaxCurrent: "200", EvMaxVoltage: "500", EvMaxPower: &power,
		},
	}

	return request
}

// A profile that the operator sends to a station of OCPP 2.0.1 is the one that
// the schedule of the EV must fit, until the station clears it.
func TestLearn_Profile201(t *testing.T) {
	t.Parallel()

	server := newEngine201()
	sessions := charging.New(server)
	commands := command201.NewCommandServiceClient(sessions)
	transaction, number := transactionID, int32(profileID)

	schedule := new(types201.ChargingScheduleType)
	schedule.ChargingRateUnit = types201.ChargingRateUnitEnumType_CHARGING_RATE_UNIT_ENUM_TYPE_W
	schedule.ChargingSchedulePeriod = append(
		schedule.ChargingSchedulePeriod,
		&types201.ChargingSchedulePeriodType{Limit: low},
	)

	sessions.Event201(stationID, event(started, nil))

	_, err := commands.SetChargingProfile(
		t.Context(), &command201.SetChargingProfileRequest{
			StationId: stationID, EvseId: evseID,
			ChargingProfile: &types201.ChargingProfileType{
				Id:                     profileID,
				ChargingProfilePurpose: types201.ChargingProfilePurposeEnumType_CHARGING_PROFILE_PURPOSE_ENUM_TYPE_TX_PROFILE,
				ChargingProfileKind:    types201.ChargingProfileKindEnumType_CHARGING_PROFILE_KIND_ENUM_TYPE_ABSOLUTE,
				TransactionId:          &transaction,
				ChargingSchedule: []*types201.ChargingScheduleType{
					schedule,
				},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if sessions.Schedule(stationID, evSchedule(high)) {
		t.Error("a schedule above the profile of the operator is good")
	}

	_, err = commands.ClearChargingProfile(
		t.Context(), &command201.ClearChargingProfileRequest{
			StationId: stationID, ChargingProfileId: &number,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if !sessions.Schedule(stationID, evSchedule(high)) {
		t.Error("a cleared profile still limits the schedule")
	}
}

// Run reports a station of OCPP 2.0.1 that refuses a profile.
func TestRun_Refused201(t *testing.T) {
	t.Parallel()

	server := newEngine201()
	server.refuses = true
	sessions := charging.New(server)
	reports := run(t, sessions)

	sessions.Event201(stationID, event(started, nil))
	wantNeeds(t, sessions, evNeeds201(), needsAccepted)

	if receive(t, reports) == nil {
		t.Error("a rejected profile is reported as accepted")
	}
}
