//go:build !unit && !integration

package commandapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/evcorehq/reference-csms/commandapi"
	"google.golang.org/grpc"
)

// slowStation is an engine whose station answers a command when the test says
// so.
type slowStation struct {
	*fakeEngine

	started chan struct{}
	answer  chan struct{}
}

func (s *slowStation) Invoke(
	ctx context.Context,
	method string,
	args, reply any,
	options ...grpc.CallOption,
) error {
	if strings.HasSuffix(method, "/Reset") {
		s.started <- struct{}{}

		<-s.answer
	}

	return s.fakeEngine.Invoke(ctx, method, args, reply, options...)
}

// A command waits for the one before it to the same station. When its client
// goes away, it is not sent.
func TestOneCommandAtATime(t *testing.T) {
	t.Parallel()

	station := &slowStation{
		fakeEngine: newEngine(ocpp16, `{"status":"RESET_STATUS_ACCEPTED"}`),
		started:    make(chan struct{}),
		answer:     make(chan struct{}),
	}
	handler := commandapi.NewHandler(station)
	first := make(chan int)

	go func() {
		code, _ := serve(t, handler, http.MethodPost, pathReset, softReset)
		first <- code
	}()

	<-station.started

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
		ctx, http.MethodPost, pathReset, strings.NewReader(softReset),
	))

	if recorder.Code == http.StatusOK {
		t.Error("the second command did not wait for the first one")
	}

	close(station.answer)

	if code := <-first; code != http.StatusOK {
		t.Errorf("first command = %d, want 200", code)
	}
}
