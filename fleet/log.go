package fleet

import (
	"slices"

	"github.com/evcorehq/ocppapi/ocpp16/events"
)

// minLimit is the smallest number of events a Log keeps.
const minLimit = 1

// none is the count of events before the first one.
const none = 0

// Log keeps the last events and the state they lead to. Build it with
// [NewLog]. It is not safe for concurrent use.
type Log struct {
	limit  int
	events []*events.Event
	seen   map[string]struct{}
	// base is the state before the first event that the Log still keeps.
	base *Fleet
	now  *Fleet
}

// NewLog returns an empty Log that keeps the last limit events, at least
// one. An older event leaves the Log, but its effect on the state stays.
func NewLog(limit int) *Log {
	return &Log{
		limit:  max(minLimit, limit),
		events: nil,
		seen:   map[string]struct{}{},
		base:   New(),
		now:    New(),
	}
}

// Append adds event and applies it to the state. It reports whether the
// event is new: the Events API can deliver one twice, and the Log then
// ignores it. The Log keeps event, so the caller must not change it.
func (l *Log) Append(event *events.Event) bool {
	eventID := event.GetEventId()

	_, repeated := l.seen[eventID]
	if repeated {
		return false
	}

	l.seen[eventID] = struct{}{}
	l.events = append(l.events, event)
	l.now.Apply(event)

	kept := keepNewest(l.events, l.limit)
	for _, dropped := range l.events[:len(l.events)-len(kept)] {
		l.base.Apply(dropped)
		delete(l.seen, dropped.GetEventId())
	}

	l.events = kept

	return true
}

// Now returns the state after the last event. It changes with the next
// Append.
func (l *Log) Now() *Fleet {
	return l.now
}

// At returns the state after the first count events that the Log keeps. It
// is a copy: a later Append does not change it.
func (l *Log) At(count int) *Fleet {
	state := l.base.clone()

	for _, event := range l.events[:min(max(none, count), len(l.events))] {
		state.Apply(event)
	}

	return state
}

// Events returns the events that the Log keeps, oldest first.
func (l *Log) Events() []*events.Event {
	return slices.Clone(l.events)
}

// LastEventID returns the id of the last event, to resume the stream of the
// Events API after it. It is empty while there is none.
func (l *Log) LastEventID() string {
	for _, newest := range keepNewest(l.events, one) {
		return newest.GetEventId()
	}

	return ""
}
