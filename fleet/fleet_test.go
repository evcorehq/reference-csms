//go:build !functional && !integration

package fleet_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/fleet"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The Charge Point, transaction and values of the tests.
const (
	stationID     = "CP001"
	subprotocol   = "ocpp1.6"
	connectorID   = 1
	transactionID = 4182
	meterStart    = 120400
	keepAll       = 100
)

// Statuses and measurands with shorter names.
const (
	available = types.ChargePointStatus_CHARGE_POINT_STATUS_AVAILABLE
	charging  = types.ChargePointStatus_CHARGE_POINT_STATUS_CHARGING
	power     = types.Measurand_MEASURAND_POWER_ACTIVE_IMPORT
	watt      = types.UnitOfMeasure_UNIT_OF_MEASURE_W
	kilowatt  = types.UnitOfMeasure_UNIT_OF_MEASURE_KW
)

// minute returns the time of the tests, count minutes after its start.
func minute(count int) time.Time {
	return time.Date(2026, time.December, 24, 22, count, 0, 0, time.UTC)
}

// feed builds events with a new id each and appends them to a Log.
type feed struct {
	log  *fleet.Log
	next int
}

func newFeed(limit int) *feed {
	return &feed{log: fleet.NewLog(limit), next: 0}
}

// add appends event, received some minutes after the start of the tests.
func add(points *feed, minutes int, event *events.Event) *events.Event {
	points.next++
	event.EventId = fmt.Sprintf("event-%d", points.next)
	event.ReceivedAt = timestamppb.New(minute(minutes))

	if event.GetStationId() == "" {
		event.StationId = stationID
	}

	points.log.Append(event)

	return event
}

// connectorOf returns connector 1 of the Charge Point of the tests.
func connectorOf(t *testing.T, points *feed) *fleet.Connector {
	t.Helper()

	station, known := points.log.Now().Station(stationID)
	if !known {
		t.Fatalf("no station %s", stationID)
	}

	connector, known := station.Connector(connectorID)
	if !known {
		t.Fatalf("no connector %d", connectorID)
	}

	return connector
}

func connected() *events.Event {
	return &events.Event{Body: &events.Event_Connected{
		Connected: &events.Connected{Subprotocol: subprotocol},
	}}
}

func disconnected() *events.Event {
	return &events.Event{Body: &events.Event_Disconnected{
		Disconnected: &events.Disconnected{Code: 1006},
	}}
}

func statusEvent(
	status types.ChargePointStatus,
	timestamp *timestamppb.Timestamp,
) *events.Event {
	return &events.Event{Body: &events.Event_StatusNotification{
		StatusNotification: &events.StatusNotification{
			ConnectorId: connectorID,
			Status:      status,
			Timestamp:   timestamp,
		},
	}}
}

func start(minutes int) *events.Event {
	return &events.Event{Body: &events.Event_StartTransaction{
		StartTransaction: &events.StartTransaction{
			ConnectorId:   connectorID,
			IdTag:         "CARD-1",
			MeterStart:    meterStart,
			Timestamp:     timestamppb.New(minute(minutes)),
			TransactionId: transactionID,
		},
	}}
}

func stop(transaction int32, data ...*types.MeterValue) *events.Event {
	return &events.Event{Body: &events.Event_StopTransaction{
		StopTransaction: &events.StopTransaction{
			TransactionId:   transaction,
			TransactionData: data,
		},
	}}
}

func meterValue(minutes int, values ...*types.SampledValue) *types.MeterValue {
	return &types.MeterValue{
		Timestamp:    timestamppb.New(minute(minutes)),
		SampledValue: values,
	}
}

func meter(minutes int, values ...*types.SampledValue) *events.Event {
	return &events.Event{Body: &events.Event_MeterValues{
		MeterValues: &events.MeterValues{
			ConnectorId: connectorID,
			MeterValue:  []*types.MeterValue{meterValue(minutes, values...)},
		},
	}}
}

func powerValue(
	value string,
	unit types.UnitOfMeasure,
	phase types.Phase,
) *types.SampledValue {
	return &types.SampledValue{
		Value: value, Measurand: power, Unit: unit, Phase: phase,
	}
}

func TestConnection(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)
	add(points, 0, connected())
	add(points, 1, disconnected())

	station, _ := points.log.Now().Station(stationID)
	if station.Connected || !station.ConnectionAt.Equal(minute(1)) ||
		station.Subprotocol != subprotocol || station.Closed.GetCode() != 1006 {
		t.Errorf("after Disconnected: %+v", station)
	}

	// A message without a Connected before it proves the connection.
	add(points, 2, statusEvent(available, nil))

	if !station.Connected || !station.ConnectionAt.Equal(minute(2)) {
		t.Errorf("after a message: %+v", station)
	}
}

func TestBootNotification(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)
	add(points, 3, bootEvent("AC-22"))

	station, _ := points.log.Now().Station(stationID)
	if station.Boot.GetChargePointModel() != "AC-22" ||
		!station.BootedAt.Equal(minute(3)) {
		t.Errorf("after BootNotification: %+v", station)
	}
}

func bootEvent(model string) *events.Event {
	return &events.Event{Body: &events.Event_BootNotification{
		BootNotification: &events.BootNotification{ChargePointModel: model},
	}}
}

// OCPP 1.6 section 6.47: without a timestamp, the time of receipt counts.
func TestStatusHistory(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)
	add(points, 1, statusEvent(available, nil))
	add(points, 2, statusEvent(available, nil))
	add(points, 9, statusEvent(charging, timestamppb.New(minute(5))))

	want := []fleet.StatusChange{
		{At: minute(1), Status: available},
		{At: minute(5), Status: charging},
	}
	if got := connectorOf(t, points).History; !slices.Equal(got, want) {
		t.Errorf("History = %v; want %v", got, want)
	}
}

func TestTransaction(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)
	add(points, 1, start(1))
	add(points, 2, meter(2,
		&types.SampledValue{Value: "128300", Unit: types.
			UnitOfMeasure_UNIT_OF_MEASURE_WH},
		&types.SampledValue{Value: "64", Measurand: types.
			Measurand_MEASURAND_SOC},
		powerValue("11", kilowatt, 0),
	))

	connector := connectorOf(t, points)
	watts, hasPower := connector.Power()
	energy, hasEnergy := connector.Energy()
	charge, hasCharge := connector.StateOfCharge()

	if !hasPower || watts != 11000 || !hasEnergy || energy != 7900 ||
		!hasCharge || charge != 64 {
		t.Errorf("Power %v, Energy %v, StateOfCharge %v; want 11000, 7900, 64",
			watts, energy, charge)
	}
}

// OCPP 1.6 section 6.49: StopTransaction names only the transaction.
func TestStopTransaction(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)
	add(points, 1, start(1))
	add(points, 2, meter(2, powerValue("11", kilowatt, 0)))
	add(points, 3, stop(transactionID+1))

	connector := connectorOf(t, points)
	if connector.Transaction == nil {
		t.Error("the stop of another transaction closed this one")
	}

	add(points, 4, stop(transactionID, meterValue(3, powerValue("5", watt, 0))))

	_, hasPower := connector.Power()
	_, hasCharge := connector.StateOfCharge()

	if connector.Transaction != nil || hasPower || hasCharge {
		t.Error("the transaction is open after its StopTransaction")
	}

	if got := len(connector.Samples(powerQuantity())); got != 2 {
		t.Errorf("%d power samples; want the one of transactionData too", got)
	}
}

func powerQuantity() fleet.Quantity {
	return fleet.Quantity{
		Measurand: power,
		Phase:     types.Phase_PHASE_UNSPECIFIED,
		Location:  types.Location_LOCATION_OUTLET,
		Unit:      watt,
	}
}

// OCPP 1.6 section 7.43: a value without a phase is the overall value.
func TestPowerOfPhases(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)
	add(points, 1, start(1))
	add(points, 2, meter(2,
		powerValue("3000", watt, types.Phase_PHASE_L1),
		powerValue("3100", watt, types.Phase_PHASE_L2_N),
		powerValue("3200", watt, types.Phase_PHASE_L3),
	))

	if got, _ := connectorOf(t, points).Power(); got != 9300 {
		t.Errorf("Power = %v; want the sum of the phases, 9300", got)
	}

	add(points, 3, meter(3, powerValue("9000", watt, 0)))

	if got, _ := connectorOf(t, points).Power(); got != 9000 {
		t.Errorf("Power = %v; want the overall value, 9000", got)
	}
}

func TestPowerBeforeTransaction(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)
	add(points, 1, meter(1, powerValue("7000", watt, 0)))
	add(points, 2, start(2))

	if got, found := connectorOf(t, points).Power(); found {
		t.Errorf("Power = %v, from before the transaction; want none", got)
	}
}

func TestSamples(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)
	add(points, 5, meter(5, powerValue("5", watt, 0)))
	add(points, 6, meter(3, powerValue("3", watt, 0)))
	add(points, 7, meter(5, powerValue("6", watt, 0)))
	add(points, 8, meter(8, powerValue("not a number", watt, 0),
		powerValue("NaN", watt, 0), powerValue("1e308", kilowatt, 0),
		&types.SampledValue{
			Value: "12", Measurand: power,
			Format: types.ValueFormat_VALUE_FORMAT_SIGNED_DATA,
		}))

	connector := connectorOf(t, points)
	want := []fleet.Sample{
		{At: minute(3), Value: 3},
		{At: minute(5), Value: 6},
	}

	if got := connector.Samples(powerQuantity()); !slices.Equal(got, want) {
		t.Errorf("Samples = %v; want %v", got, want)
	}

	quantities := []fleet.Quantity{powerQuantity()}
	if got := connector.Quantities(); !slices.Equal(got, quantities) {
		t.Errorf("Quantities = %v; want %v", got, quantities)
	}
}

func TestFleetPower(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)
	add(points, 1, start(1))
	add(points, 2, meter(2, powerValue("7", kilowatt, 0)))
	add(points, 3, statusEvent(charging, nil))
	add(points, 4, disconnected())

	want := []fleet.Sample{
		{At: minute(1), Value: 0},
		{At: minute(2), Value: 7000},
		{At: minute(4), Value: 0},
	}
	if got := points.log.Now().Power(); !slices.Equal(got, want) {
		t.Errorf("Power = %v; want %v", got, want)
	}
}

func TestStationsOrdered(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)

	for _, id := range []string{"CP003", stationID, "CP002"} {
		event := connected()
		event.StationId = id
		add(points, 1, event)
	}

	stations := points.log.Now().Stations()
	got := make([]string, 0, len(stations))

	for _, station := range stations {
		got = append(got, station.ID)
	}

	if want := []string{stationID, "CP002", "CP003"}; !slices.Equal(got, want) {
		t.Errorf("Stations = %v; want %v", got, want)
	}
}
