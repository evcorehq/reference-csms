//go:build !unit && !integration

package tui

import (
	"fmt"
	"net"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/evcorehq/ocppapi/ocpp16/events"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// eventServer is an Events API that has six events and breaks the stream
// after each second one.
type eventServer struct {
	events.UnimplementedEventsServiceServer

	asked chan string
}

func (s *eventServer) Subscribe(
	request *events.SubscribeRequest,
	stream grpc.ServerStreamingServer[events.SubscribeResponse],
) error {
	s.asked <- request.GetAfterEventId()

	after, _ := strconv.Atoi(request.GetAfterEventId())
	for id := after + 1; id <= min(6, after+2); id++ {
		err := stream.Send(&events.SubscribeResponse{
			Event: &events.Event{EventId: strconv.Itoa(id)},
		})
		if err != nil {
			return fmt.Errorf("send: %w", err)
		}
	}

	if after+2 < 6 {
		return status.Error(codes.Unavailable, "restart")
	}

	<-stream.Context().Done()

	return nil
}

// follow serves an Events API and returns a Stream that follows it and does
// not wait between two tries.
func follow(t *testing.T, server events.EventsServiceServer) *Stream {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(
		t.Context(), "tcp", "127.0.0.1:0",
	)
	if err != nil {
		t.Fatal(err)
	}

	program := grpc.NewServer()
	events.RegisterEventsServiceServer(program, server)

	go func() { _ = program.Serve(listener) }()

	t.Cleanup(program.Stop)

	conn, err := grpc.NewClient(
		listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	stream := NewStream(events.NewEventsServiceClient(conn))
	stream.wait = func(int) time.Duration { return time.Millisecond }

	go stream.Follow(t.Context())

	return stream
}

// receive returns the ids of the next count events.
func receive(stream *Stream, count int) []string {
	var ids []string

	for len(ids) < count {
		batch, isEvents := stream.next().(eventsMsg)
		if !isEvents {
			continue
		}

		for _, event := range batch {
			ids = append(ids, event.GetEventId())
		}
	}

	return ids
}

// TestFollowResumes checks that a broken stream goes on after the last
// event, so the TUI gets each event once.
func TestFollowResumes(t *testing.T) {
	t.Parallel()

	server := &eventServer{asked: make(chan string, 3)}
	got := receive(follow(t, server), 6)

	want := []string{"1", "2", "3", "4", "5", "6"}
	if !slices.Equal(got, want) {
		t.Errorf("events %v, want %v", got, want)
	}

	for _, want := range []string{"", "2", "4"} {
		if after := <-server.asked; after != want {
			t.Errorf("after_event_id = %q, want %q", after, want)
		}
	}
}

// TestFollowReportsFailure checks that the TUI learns why there are no
// events: this server does not have the service.
func TestFollowReportsFailure(t *testing.T) {
	t.Parallel()

	stream := follow(t, events.UnimplementedEventsServiceServer{})

	for {
		link, isLink := stream.next().(linkMsg)
		if !isLink || link.problem == nil {
			continue
		}

		if link.problem.Code() != codes.Unimplemented {
			t.Errorf("problem = %v, want Unimplemented", link.problem)
		}

		return
	}
}

func TestRetryWait(t *testing.T) {
	t.Parallel()

	for attempt, want := range []float64{1, 2, 4, 8, 16, 30, 30} {
		if got := retryWait(attempt).Seconds(); got != want {
			t.Errorf("retryWait(%d) = %v s, want %v", attempt, got, want)
		}
	}
}
