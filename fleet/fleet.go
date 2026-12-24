package fleet

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/evcorehq/ocppapi/ocpp16/events"
)

// maxPowerSamples is the number of samples that [Fleet.Power] keeps.
const maxPowerSamples = 2048

// one asks [keepNewest] for the last item alone.
const one = 1

// Fleet is the state of every Charge Point that sent an event. Build it
// with [New]. It is not safe for concurrent use.
type Fleet struct {
	stations map[string]*Station
	power    []Sample
}

// New returns a Fleet without Charge Points.
func New() *Fleet {
	return &Fleet{stations: map[string]*Station{}, power: nil}
}

// Apply changes the state with event. The caller passes the events in the
// order of the Events API and each one once; [Log] takes care of both.
func (f *Fleet) Apply(event *events.Event) {
	stationID := event.GetStationId()

	station, known := f.stations[stationID]
	if !known {
		station = newStation(stationID)
		f.stations[stationID] = station
	}

	receivedAt := event.GetReceivedAt().AsTime()
	station.apply(event, receivedAt)
	f.recordPower(receivedAt)
}

// Stations returns every Charge Point, ordered by its identity.
func (f *Fleet) Stations() []*Station {
	return slices.SortedFunc(
		maps.Values(f.stations),
		func(a, b *Station) int { return strings.Compare(a.ID, b.ID) },
	)
}

// Station returns the Charge Point with the given identity, and whether
// there is one.
func (f *Fleet) Station(stationID string) (*Station, bool) {
	station, known := f.stations[stationID]

	return station, known
}

// Power returns the total active power of the open transactions over time,
// in W, oldest first. It has a sample for each change.
func (f *Fleet) Power() []Sample {
	return slices.Clone(f.power)
}

// recordPower adds the total power at the given time, when it changed.
func (f *Fleet) recordPower(measuredAt time.Time) {
	var total float64

	for _, station := range f.stations {
		total += station.Power()
	}

	for _, newest := range keepNewest(f.power, one) {
		if newest.Value == total {
			return
		}
	}

	f.power = appendBounded(
		f.power,
		Sample{At: measuredAt, Value: total},
		maxPowerSamples,
	)
}

// clone returns a copy that shares no changing state with f.
func (f *Fleet) clone() *Fleet {
	stations := make(map[string]*Station, len(f.stations))
	for stationID, station := range f.stations {
		stations[stationID] = station.clone()
	}

	return &Fleet{stations: stations, power: slices.Clone(f.power)}
}

// appendBounded appends item to list and drops the oldest items above
// limit.
func appendBounded[T any](list []T, item T, limit int) []T {
	return keepNewest(append(list, item), limit)
}

// keepNewest returns the last items of list, at most limit.
func keepNewest[T any](list []T, limit int) []T {
	if len(list) <= limit {
		return list
	}

	return list[len(list)-limit:]
}
