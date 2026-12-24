package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"google.golang.org/grpc/status"
)

const (
	// firstRetry and lastRetry bound the wait before the TUI opens the
	// stream again. Each failure doubles it.
	firstRetry = time.Second
	lastRetry  = 30 * time.Second
	// maxBatch is the number of events that one update takes at most, so
	// the screen stays alive while a long history arrives.
	maxBatch = 512
)

// linkMsg tells that the stream opened, with a nil problem, or why it is
// closed.
type linkMsg struct {
	problem *status.Status
}

// eventsMsg carries events, in the order of the stream.
type eventsMsg []*events.Event

// Stream follows the engine's Events API. Build it with [NewStream] and run
// [Stream.Follow] beside the program.
type Stream struct {
	client events.EventsServiceClient
	link   chan *status.Status
	events chan *events.Event
	wait   func(attempt int) time.Duration
}

// NewStream returns a Stream that reads from client.
func NewStream(client events.EventsServiceClient) *Stream {
	return &Stream{
		client: client,
		link:   make(chan *status.Status),
		events: make(chan *events.Event, maxBatch),
		wait:   retryWait,
	}
}

// Follow reads the events until ctx ends. When the stream breaks, it opens
// a new one after the last event it got, as SubscribeRequest.after_event_id
// allows.
func (s *Stream) Follow(ctx context.Context) {
	lastEventID := ""

	for attempt := 0; ctx.Err() == nil; attempt++ {
		newest, problem := s.read(ctx, lastEventID)
		if newest != lastEventID {
			lastEventID = newest
			attempt = 0
		}

		select {
		case s.link <- problem:
		case <-ctx.Done():
			return
		}

		select {
		case <-time.After(s.wait(attempt)):
		case <-ctx.Done():
			return
		}
	}
}

// read opens one stream after the event with the given id and passes its
// events on until it breaks. It returns the id of the last event.
func (s *Stream) read(
	ctx context.Context,
	lastEventID string,
) (string, *status.Status) {
	stream, err := s.client.Subscribe(
		ctx,
		&events.SubscribeRequest{AfterEventId: lastEventID},
	)
	if err != nil {
		return lastEventID, status.Convert(err)
	}

	select {
	case s.link <- nil:
	case <-ctx.Done():
		return lastEventID, status.FromContextError(ctx.Err())
	}

	for {
		response, err := stream.Recv()
		if err != nil {
			return lastEventID, status.Convert(err)
		}

		select {
		case s.events <- response.GetEvent():
			lastEventID = response.GetEvent().GetEventId()
		case <-ctx.Done():
			return lastEventID, status.FromContextError(ctx.Err())
		}
	}
}

// next waits for the next news of the stream. It takes the events that are
// already there together.
//
//nolint:ireturn // tea.Cmd asks for this signature
func (s *Stream) next() tea.Msg {
	select {
	case problem := <-s.link:
		return linkMsg{problem: problem}
	case first := <-s.events:
		return s.batch(first)
	}
}

// batch returns first and the events that wait behind it.
func (s *Stream) batch(first *events.Event) eventsMsg {
	batch := eventsMsg{first}

	for len(batch) < maxBatch {
		select {
		case event := <-s.events:
			batch = append(batch, event)
		default:
			return batch
		}
	}

	return batch
}

// retryWait returns the wait after a number of failures in a row.
func retryWait(attempt int) time.Duration {
	wait := firstRetry
	for range attempt {
		wait = min(lastRetry, wait+wait)
	}

	return wait
}
