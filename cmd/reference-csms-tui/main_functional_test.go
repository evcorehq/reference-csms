//go:build !unit && !integration

package main

import (
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/reference-csms/engineapi"
	"google.golang.org/grpc"
)

// engine is an Events API with one event.
type engine struct {
	events.UnimplementedEventsServiceServer
}

func (*engine) Subscribe(
	_ *events.SubscribeRequest,
	stream grpc.ServerStreamingServer[events.SubscribeResponse],
) error {
	err := stream.Send(&events.SubscribeResponse{Event: &events.Event{
		EventId: "1", StationId: "CP001",
		Body: &events.Event_Connected{Connected: &events.Connected{
			Subprotocol: "ocpp1.6",
		}},
	}})
	if err != nil {
		return fmt.Errorf("send: %w", err)
	}

	<-stream.Context().Done()

	return nil
}

// watcher is a terminal that tells when the program wrote a text.
type watcher struct {
	text  string
	seen  strings.Builder
	found chan struct{}
}

func (w *watcher) Write(data []byte) (int, error) {
	before := strings.Contains(w.seen.String(), w.text)

	_, _ = w.seen.Write(data)
	if !before && strings.Contains(w.seen.String(), w.text) {
		close(w.found)
	}

	return len(data), nil
}

// TestRun shows an event of the engine and quits on q.
func TestRun(t *testing.T) {
	t.Parallel()

	listener, err := new(net.ListenConfig).Listen(
		t.Context(), "tcp", "127.0.0.1:0",
	)
	if err != nil {
		t.Fatal(err)
	}

	server := grpc.NewServer()
	events.RegisterEventsServiceServer(server, &engine{})

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	keys, keyboard := io.Pipe()
	terminal := &watcher{text: "CP001", found: make(chan struct{})}
	ended := make(chan error, 1)

	go func() {
		ended <- run(
			t.Context(),
			func(name string) string {
				if name == engineapi.EnvCAFile {
					return ""
				}

				return listener.Addr().String()
			},
			tea.WithInput(keys),
			tea.WithOutput(terminal),
			tea.WithWindowSize(100, 30),
			tea.WithoutSignalHandler(),
		)
	}()

	select {
	case <-terminal.found:
	case err := <-ended:
		t.Fatalf("run ended before it showed the event: %v", err)
	}

	_, _ = keyboard.Write([]byte("q"))

	err = <-ended
	if err != nil {
		t.Errorf("run: %v", err)
	}
}

// TestRunBadAddress checks that a wrong setting ends the program.
func TestRunBadAddress(t *testing.T) {
	t.Parallel()

	err := run(t.Context(), func(name string) string {
		if name == engineapi.EnvCAFile {
			return ""
		}

		return "%zz://"
	})
	if err == nil {
		t.Error("run with a wrong address: error = nil")
	}
}
