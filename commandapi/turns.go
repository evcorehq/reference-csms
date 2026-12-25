package commandapi

import (
	"context"
	"strings"
	"sync"
)

// turns lets the commands to one station run one after the other, in the way
// that the engine sends them: one CALL at a time (Part 4, section 4.1.1). So a
// command that follows GetVariables knows the limits in its answer. The zero
// value is ready. It is safe for concurrent use.
type turns struct {
	stations sync.Map
}

// oneCommand is how many commands to one station run at a time.
const oneCommand = 1

// wait returns when no other command to the station runs, or with the error of
// ctx. The caller calls the function it returns when its command has ended.
func (t *turns) wait(
	ctx context.Context,
	stationID string,
) (func(), error) {
	kept, _ := t.stations.LoadOrStore(
		strings.ToLower(stationID), make(chan struct{}, oneCommand),
	)

	turn, isChannel := kept.(chan struct{})
	if !isChannel {
		// Unreachable: only this function stores values.
		return func() {}, nil
	}

	select {
	case turn <- struct{}{}:
		return func() { <-turn }, nil
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck // the caller reads it
	}
}
