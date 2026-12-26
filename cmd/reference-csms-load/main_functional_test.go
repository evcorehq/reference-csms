//go:build !unit && !integration

package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/reference-csms/engineapi"
	"github.com/evcorehq/reference-csms/token"
	"github.com/evcorehq/reference-csms/tokenapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const testKey = "00112233445566778899aabbccddeeff"

// engine is an Administration API that keeps the stations it gets. It refuses
// the station "bad".
type engine struct {
	admin.UnimplementedAdministrationServiceServer

	stations map[string]*admin.CreateStationRequest
}

func (e *engine) CreateStation(
	_ context.Context,
	request *admin.CreateStationRequest,
) (*admin.CreateStationResponse, error) {
	stationID := request.GetStationId()
	if stationID == "bad" {
		return nil, status.Error(codes.InvalidArgument, "station_id is wrong")
	}

	if e.stations[stationID] != nil {
		return nil, status.Error(codes.AlreadyExists, "station exists")
	}

	e.stations[stationID] = request

	return &admin.CreateStationResponse{}, nil
}

// start serves an engine and a token API, and returns them with the settings
// of the program.
func start(
	t *testing.T,
) (*engine, *token.MemoryStore, func(string) string) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(
		t.Context(), "tcp", "127.0.0.1:0",
	)
	if err != nil {
		t.Fatal(err)
	}

	stations := &engine{stations: map[string]*admin.CreateStationRequest{}}
	server := grpc.NewServer()
	admin.RegisterAdministrationServiceServer(server, stations)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	cards := new(token.MemoryStore)
	operator := httptest.NewServer(tokenapi.NewHandler(cards))
	t.Cleanup(operator.Close)

	settings := map[string]string{
		engineapi.EnvAddress:  listener.Addr().String(),
		engineapi.EnvToken:    "secret",
		envOperatorAPIAddress: strings.TrimPrefix(operator.URL, "http://"),
	}

	return stations, cards, func(name string) string { return settings[name] }
}

// TestRun loads the same list twice: the second time changes nothing.
func TestRun(t *testing.T) {
	t.Parallel()

	stations, cards, getenv := start(t)

	const list = `[{"station_id":"cp001","card":"EC000001"},
		{"station_id":"cp002","basic_auth_password":"` + testKey + `"}]`

	for _, want := range []string{
		"2 stations created, 0 were there already\n",
		"0 stations created, 2 were there already\n",
	} {
		var output strings.Builder

		err := run(t.Context(), getenv, strings.NewReader(list), &output)
		if err != nil {
			t.Fatal(err)
		}

		if output.String() != want {
			t.Errorf("output = %q, want %q", output.String(), want)
		}
	}

	checkStations(t, stations)
	checkCards(t, cards)
}

// checkStations checks the profile and the password of each station.
func checkStations(t *testing.T, stations *engine) {
	t.Helper()

	first, second := stations.stations["cp001"], stations.stations["cp002"]
	if first.GetSecurityProfile() != 0 || first.AuthorizationKey != nil {
		t.Errorf("cp001 = %v, want security profile 0 and no key", first)
	}

	if second.GetSecurityProfile() != 1 ||
		second.GetAuthorizationKey() != testKey {
		t.Errorf("cp002 = %v, want security profile 1 and its key", second)
	}
}

// checkCards checks that the one card is accepted.
func checkCards(t *testing.T, cards *token.MemoryStore) {
	t.Helper()

	known, err := cards.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if len(known) != 1 || known[0].ID.String() != "EC000001" ||
		known[0].Status != token.StatusAccepted {
		t.Errorf("cards = %v, want EC000001, Accepted", known)
	}
}

// TestRunErrors checks that each failure names its cause.
func TestRunErrors(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, list, want string }{
		{"not JSON", "cp001", "read the stations"},
		{"refused station", `[{"station_id":"bad"}]`, `station "bad"`},
		{
			"refused card",
			`[{"station_id":"cp001","card":"` +
				strings.Repeat("x", 300) + `"}]`,
			"refused the card",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, _, getenv := start(t)

			err := run(
				t.Context(), getenv, strings.NewReader(test.list), io.Discard,
			)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("run = %v, want an error with %q", err, test.want)
			}
		})
	}
}

// TestRunNoToken checks that the program needs the token of the engine.
func TestRunNoToken(t *testing.T) {
	t.Parallel()

	err := run(
		t.Context(), func(string) string { return "" },
		strings.NewReader("[]"), io.Discard,
	)
	if !errors.Is(err, engineapi.ErrNoToken) {
		t.Errorf("run = %v, want %v", err, engineapi.ErrNoToken)
	}
}

// TestRunNoOperator checks a reference CSMS that does not run.
func TestRunNoOperator(t *testing.T) {
	t.Parallel()

	_, _, getenv := start(t)
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()

	err := run(
		t.Context(),
		func(name string) string {
			if name == envOperatorAPIAddress {
				return strings.TrimPrefix(gone.URL, "http://")
			}

			return getenv(name)
		},
		strings.NewReader(`[{"station_id":"cp001","card":"EC000001"}]`),
		io.Discard,
	)
	if err == nil || !strings.Contains(err.Error(), `card "EC000001"`) {
		t.Errorf("run = %v, want an error with the card", err)
	}
}
