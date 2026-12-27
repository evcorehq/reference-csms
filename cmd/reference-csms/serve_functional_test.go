//go:build !unit && !integration

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"

	apidecider "github.com/evcorehq/ocppapi/ocpp16/decider"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/decider/ocpp16"
	"github.com/evcorehq/reference-csms/decider/ocpp201"
	"github.com/evcorehq/reference-csms/decider/ocpp21"
	"github.com/evcorehq/reference-csms/token"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var errStop = errors.New("stop failed")

// oneServeResult is the buffer of the channel of serve's result.
const oneServeResult = 1

// loopback returns a listener on a free loopback port.
func loopback(t *testing.T) net.Listener {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(
		t.Context(), "tcp", "127.0.0.1:0",
	)
	if err != nil {
		t.Fatal(err)
	}

	return listener
}

// authorize sends Authorize.req for idTag to the Decider at address.
func authorize(
	t *testing.T,
	address, idTag string,
) types.AuthorizationStatus {
	t.Helper()

	conn, err := grpc.NewClient(
		address, grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = conn.Close() }()

	answer, err := apidecider.NewDeciderServiceClient(conn).Authorize(
		t.Context(),
		&apidecider.AuthorizeRequest{StationId: "CP001", IdTag: idTag},
	)
	if err != nil {
		t.Fatal(err)
	}

	return answer.GetIdTagInfo().GetStatus()
}

// get sends GET to url and returns the status code.
func get(t *testing.T, url string) int {
	t.Helper()

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, url, nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()

	return response.StatusCode
}

// putBlocked stores the token CARD-1, which is blocked.
func putBlocked(t *testing.T, tokens token.Store) {
	t.Helper()

	err := tokens.Put(t.Context(), token.Token{
		ID: "CARD-1", Status: token.StatusBlocked, GroupID: "",
		Account: token.Account{},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// serve runs the token API and the Decider service, both reach the same
// token table, and both stop cleanly when the context ends.
func TestServeStopsOnCancel(t *testing.T) {
	t.Parallel()

	var tokens token.MemoryStore

	putBlocked(t, &tokens)

	services201 := new(ocpp201.Services)
	services21 := new(ocpp21.Services)
	answers := decider.New(&tokens, new(boot.MemoryStore))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	apiListener, deciderListener := loopback(t), loopback(t)

	var logs bytes.Buffer

	logger := slog.New(slog.NewTextHandler(&logs, nil))
	done := make(chan error, oneServeResult)

	go func() {
		done <- serve(ctx, logger,
			httpService(ctx, "api", apiListener, http.NotFoundHandler()),
			deciderService(deciderListener, deciders{
				ocpp16:  ocpp16.NewServer(answers, nil),
				ocpp201: ocpp201.NewServer(answers, *services201),
				ocpp21:  ocpp21.NewServer(answers, *services21),
			}),
		)
	}()

	code := get(t, "http://"+apiListener.Addr().String())
	if code != http.StatusNotFound {
		t.Errorf("GET / = %d; want 404", code)
	}

	got := authorize(t, deciderListener.Addr().String(), "card-1")
	if got != types.AuthorizationStatus_AUTHORIZATION_STATUS_BLOCKED {
		t.Errorf("Authorize(card-1) = %v; want Blocked", got)
	}

	cancel()

	err := <-done
	if err != nil {
		t.Fatalf("serve error = %v", err)
	}

	wants := []string{
		"reference CSMS started", "api=127.0.0.1:", "decider=127.0.0.1:",
		"reference CSMS stopped",
	}

	for _, want := range wants {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs = %q, want %q", logs.String(), want)
		}
	}
}

// serve returns the error of a service that cannot serve, and of one that
// cannot stop, and stops the others.
func TestServeFails(t *testing.T) {
	t.Parallel()

	closed := loopback(t)
	_ = closed.Close()

	logger := slog.New(slog.DiscardHandler)
	stopped := make(chan struct{})
	broken := service{
		serve: func(net.Listener) error {
			<-stopped

			return nil
		},
		stop: func(context.Context) error {
			close(stopped)

			return errStop
		},
		listener: loopback(t),
		name:     "broken",
	}

	err := serve(t.Context(), logger,
		httpService(t.Context(), "api", closed, http.NotFoundHandler()),
		broken,
	)
	if err == nil || !errors.Is(err, errStop) ||
		!strings.Contains(err.Error(), "api: ") {
		t.Fatalf("serve error = %v; want the api and the stop errors", err)
	}
}
