//go:build !functional && !integration

package fleet_test

import (
	"testing"

	"github.com/evcorehq/reference-csms/fleet"
)

// The Events API delivers at least once (ocppapi, EventsService).
func TestLogDropsRepeatedEvent(t *testing.T) {
	t.Parallel()

	points := newFeed(keepAll)
	first := add(points, 1, statusEvent(available, nil))
	add(points, 2, statusEvent(charging, nil))

	if points.log.Append(first) {
		t.Error("Append reports a repeated event as new")
	}

	status := connectorOf(t, points).Status.GetStatus()
	if status != charging || len(points.log.Events()) != 2 {
		t.Errorf("a repeated event changed the state: %v", status)
	}

	if got := points.log.LastEventID(); got != "event-2" {
		t.Errorf("LastEventID = %q; want event-2", got)
	}
}

func TestLogEmpty(t *testing.T) {
	t.Parallel()

	log := fleet.NewLog(0)
	if log.LastEventID() != "" || len(log.At(1).Stations()) != 0 {
		t.Error("an empty Log holds an event")
	}
}

// TestLogAt rebuilds each earlier state, also after the first events left
// the Log.
func TestLogAt(t *testing.T) {
	t.Parallel()

	const limit = 2

	points := newFeed(limit)
	add(points, 1, start(1))
	add(points, 2, meter(2, powerValue("1000", watt, 0)))
	add(points, 3, meter(3, powerValue("2000", watt, 0)))
	add(points, 4, meter(4, powerValue("3000", watt, 0)))

	// The Log keeps the last two events, so its base holds 1000 W.
	for count, want := range []float64{1000, 2000, 3000, 3000} {
		station, known := points.log.At(count).Station(stationID)
		if !known || station.Power() != want {
			t.Errorf("At(%d): %v W; want %v", count, station.Power(), want)
		}
	}

	if got := len(points.log.Events()); got != limit {
		t.Errorf("the Log keeps %d events; want %d", got, limit)
	}
}

// A state of the past does not change with the events after it.
func TestLogAtIsCopy(t *testing.T) {
	t.Parallel()

	points := newFeed(1)
	add(points, 1, start(1))
	add(points, 2, meter(2, powerValue("1000", watt, 0)))

	past, _ := points.log.At(0).Station(stationID)

	add(points, 3, stop(transactionID))
	add(points, 4, disconnected())

	connector, _ := past.Connector(connectorID)
	if !past.Connected || connector.Transaction == nil {
		t.Error("a later event changed the state of the past")
	}
}
