package boot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
)

const (
	// defaultInterval is the heartbeat interval of an accepted station, in
	// seconds. The spec leaves the value to the CSMS.
	defaultInterval = 60
	// minInterval is the shortest interval.
	minInterval = 0
)

var (
	// ErrInvalidStatus is returned for a [Status] that no spec defines.
	ErrInvalidStatus = errors.New("boot: invalid status")
	// ErrInvalidInterval is returned for a negative interval.
	ErrInvalidInterval = errors.New("boot: negative interval")
)

// Status is the registration status of a station. OCPP 1.6
// (RegistrationStatus, section 7.35) and OCPP 2.0.1 and 2.1
// (RegistrationStatusEnumType) define the same three.
type Status string

// The registration statuses.
const (
	// StatusAccepted: the CSMS accepts the station.
	StatusAccepted Status = "Accepted"
	// StatusPending: the CSMS is not ready to accept the station.
	StatusPending Status = "Pending"
	// StatusRejected: the CSMS does not accept the station.
	StatusRejected Status = "Rejected"
)

// Answer is what a station gets when it boots. Build it with [NewAnswer].
type Answer struct {
	// Status is the registration status.
	Status Status
	// Interval is the heartbeat interval of an accepted station, in seconds,
	// and the wait before the next BootNotification of any other one. With 0
	// the station chooses.
	Interval int32
}

// NewAnswer returns the Answer with status and interval, or an error that
// wraps [ErrInvalidStatus] or [ErrInvalidInterval].
func NewAnswer(status string, interval int32) (Answer, error) {
	switch Status(status) {
	case StatusAccepted, StatusPending, StatusRejected:
	default:
		return Answer{}, fmt.Errorf("%w: %q", ErrInvalidStatus, status)
	}

	if interval < minInterval {
		return Answer{}, fmt.Errorf("%w: %d", ErrInvalidInterval, interval)
	}

	return Answer{Status: Status(status), Interval: interval}, nil
}

// Default returns the Answer of a station that has none of its own: Accepted,
// with a heartbeat interval of 60 seconds.
func Default() Answer {
	return Answer{Status: StatusAccepted, Interval: defaultInterval}
}

// Store keeps the answers.
//
// A Store matches station ids without regard to case, as the engine does. Get
// returns [Default] for a station that has no answer. Put adds the answer of
// the station, or replaces it.
type Store interface {
	Get(ctx context.Context, stationID string) (Answer, error)
	Put(ctx context.Context, stationID string, answer Answer) error
}

// MemoryStore is a [Store] that keeps the answers in memory. It is safe for
// concurrent use. Its zero value is an empty store, ready to use.
type MemoryStore struct {
	mu      sync.RWMutex
	answers map[string]Answer
}

var _ Store = (*MemoryStore)(nil)

// Get implements [Store].
func (m *MemoryStore) Get(
	_ context.Context,
	stationID string,
) (Answer, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	found, ok := m.answers[strings.ToLower(stationID)]
	if !ok {
		return Default(), nil
	}

	return found, nil
}

// Put implements [Store].
func (m *MemoryStore) Put(
	_ context.Context,
	stationID string,
	answer Answer,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.answers == nil {
		m.answers = make(map[string]Answer)
	}

	m.answers[strings.ToLower(stationID)] = answer

	return nil
}
