//go:build !unit && !functional

package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	apidecider "github.com/evcorehq/ocppapi/ocpp16/decider"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/engineapi"
	"github.com/evcorehq/reference-csms/internal/testutil/pgtest"
	"github.com/evcorehq/testkit/testdb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// startTimeout bounds the wait for the program to start.
const startTimeout = 30 * time.Second

// oneResult is the buffer of a channel that carries one result.
const oneResult = 1

const (
	started = "reference CSMS started"
	stopped = "reference CSMS stopped"
)

// getenvOf returns a getenv function over values, in place of os.Getenv.
func getenvOf(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

// startWriter keeps the program's logs and closes ready at the first write
// that holds started.
type startWriter struct {
	ready chan struct{}
	logs  bytes.Buffer
	mu    sync.Mutex
	once  sync.Once
}

func (w *startWriter) Write(line []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if bytes.Contains(line, []byte(started)) {
		w.once.Do(func() { close(w.ready) })
	}

	return w.logs.Write(line) //nolint:wrapcheck // bytes.Buffer never fails
}

func (w *startWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.logs.String()
}

// The program migrates a real PostgreSQL 19 database, starts, serves the
// token API and the Decider on the token table, and stops when its context
// ends.
func TestRun(t *testing.T) {
	t.Parallel()

	getenv := getenvOf(map[string]string{
		envDatabaseURL:              pgtest.URL(t, testdb.Pool(t)),
		envOperatorAPIListenAddress: "127.0.0.1:0",
		envDeciderListenAddress:     "127.0.0.1:0",
		// Port 1 on the loopback address refuses the connection: no
		// engine runs here.
		engineapi.EnvAddress: "127.0.0.1:1",
		engineapi.EnvToken:   "0123456789abcdef0123456789abcdef",
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	logs := &startWriter{
		ready: make(chan struct{}),
		logs:  bytes.Buffer{},
		mu:    sync.Mutex{},
		once:  sync.Once{},
	}
	done := make(chan error, oneResult)

	go func() { done <- run(ctx, getenv, logs) }()

	select {
	case <-logs.ready:
	case err := <-done:
		t.Fatalf("run ended before the start: %v", err)
	case <-time.After(startTimeout):
		t.Fatalf("not started after %v; logs %q", startTimeout, logs)
	}

	checkTokenAPI(t, address(t, logs.String(), apiLine))
	checkDecider(t, address(t, logs.String(), deciderLine))
	checkCommandNoEngine(t, address(t, logs.String(), apiLine))

	cancel()

	err := <-done
	if err != nil {
		t.Fatalf("run error = %v", err)
	}

	if !strings.Contains(logs.String(), stopped) {
		t.Errorf("logs = %q, want %q", logs.String(), stopped)
	}
}

// httpScheme starts the URL of the HTTP API.
const httpScheme = "http://"

// addressGroup is the group of apiLine and deciderLine that holds the
// address.
const addressGroup = 1

// apiLine and deciderLine find the addresses of the token API and of the
// Decider in the start log line.
var (
	apiLine     = regexp.MustCompile(`api=(\S+)`)
	deciderLine = regexp.MustCompile(`decider=(\S+)`)
)

// address returns the address that line finds in logs.
func address(t *testing.T, logs string, line *regexp.Regexp) string {
	t.Helper()

	found := line.FindStringSubmatch(logs)
	if found == nil {
		t.Fatalf("no %s in the logs %q", line, logs)
	}

	return found[addressGroup]
}

// checkDecider asks the Decider at address to authorize the token that
// checkTokenAPI stored, so the Decider reads the PostgreSQL token table.
func checkDecider(t *testing.T, address string) {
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
		&apidecider.AuthorizeRequest{StationId: "CP001", IdTag: "card-1"},
	)

	blocked := types.AuthorizationStatus_AUTHORIZATION_STATUS_BLOCKED
	if err != nil || answer.GetIdTagInfo().GetStatus() != blocked {
		t.Fatalf("Authorize(card-1) = %v, %v; want Blocked", answer, err)
	}
}

// checkTokenAPI stores a token through the token API at address and reads
// it back, so the API reaches the PostgreSQL token table.
func checkTokenAPI(t *testing.T, address string) {
	t.Helper()

	url := httpScheme + address + "/tokens/CARD-1"

	put, err := http.NewRequestWithContext(
		t.Context(), http.MethodPut, url,
		strings.NewReader(`{"status":"Blocked"}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	answer := send(t, put)
	if answer != `{"id":"CARD-1","status":"Blocked"}`+"\n" {
		t.Fatalf("PUT %s = %q", url, answer)
	}

	get, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, httpScheme+address+"/tokens/card-1", nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	answer = send(t, get)
	if answer != `{"id":"CARD-1","status":"Blocked"}`+"\n" {
		t.Fatalf("GET %s = %q", url, answer)
	}
}

// checkCommandNoEngine sends an operator command through the HTTP API at
// address while no engine answers: it must get 503, nothing sent.
func checkCommandNoEngine(t *testing.T, address string) {
	t.Helper()

	url := httpScheme + address + "/stations/CP001/commands/Reset"

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, url, strings.NewReader(`{"type":"Soft"}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("POST %s with no engine = %d; want 503",
			url, response.StatusCode)
	}
}

// send sends request, checks that it gets 200 and returns the body.
func send(t *testing.T, request *http.Request) string {
	t.Helper()

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s %s = %d %q", request.Method, request.URL,
			response.StatusCode, body)
	}

	return string(body)
}
