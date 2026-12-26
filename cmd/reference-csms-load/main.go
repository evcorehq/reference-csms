// Command reference-csms-load creates many stations at once: it adds each one
// to the evcore OCPP engine, and its card to the token table of the reference
// CSMS. The engine refuses a station that it does not know, so load the
// stations before they connect.
//
// It reads the stations from its standard input, as a JSON array:
//
//	[{"station_id": "cp001", "card": "EC000001",
//	  "basic_auth_password": "00112233445566778899aabbccddeeff"}]
//
// The card is the idTag that the station presents, and is accepted. The
// password is the AuthorizationKey of OCPP 1.6, 16 to 20 bytes in hexadecimal:
// a station with one gets security profile 1, and one without gets profile 0.
// Both members are optional. The command fleet list of vevse, from
// github.com/evcorehq/virtual-evse, writes this format:
//
//	vevse fleet list --profile cp.json --output json | reference-csms-load
//
// A station that the engine already has stays as it is, so the same list can
// be loaded again. The command stops at the first error.
//
// It reads its settings from the environment:
//
//	OCPP_ENGINE_API_ADDRESS
//	                   Optional. The engine's API, as host:port (gRPC). The
//	                   default is localhost:8080, the engine's own
//	                   default.
//	OCPP_ENGINE_API_TOKEN
//	                   Required. The token of the engine's API: its
//	                   OCPP_API_TOKEN.
//	OCPP_ENGINE_API_CA_FILE
//	                   Optional. A PEM file with the CAs that signed the
//	                   certificate of the engine's API. It turns on TLS.
//	OCPP_OPERATOR_API_ADDRESS
//	                   Optional. The HTTP API of the reference CSMS, as
//	                   host:port. The default is localhost:8081, its own
//	                   default.
package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"

	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/reference-csms/engineapi"
	"github.com/evcorehq/reference-csms/token"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// exitFailure is the exit code when the program fails.
const exitFailure = 1

// envOperatorAPIAddress is the environment variable with the address of the
// reference CSMS. Package engineapi reads the settings of the engine's API.
const envOperatorAPIAddress = "OCPP_OPERATOR_API_ADDRESS"

// defaultOperatorAPIAddress is the default port of the reference CSMS, on
// this host.
const defaultOperatorAPIAddress = "localhost:8081"

// The security profiles that a station can get.
const (
	noSecurityProfile = 0
	// basicAuthProfile is the profile of a station with a password.
	basicAuthProfile = 1
)

// maxAnswer bounds the part of a refused answer that an error shows.
const maxAnswer = 1 << 10

// errRefused reports a card that the reference CSMS did not take.
var errRefused = errors.New("the reference CSMS refused the card")

// station is one station of the list.
//
//nolint:tagliatelle // the names that vevse writes
type station struct {
	ID       string `json:"station_id"`
	Card     string `json:"card"`
	Password string `json:"basic_auth_password"`
}

// loader creates stations and cards.
type loader struct {
	engine   admin.AdministrationServiceClient
	operator string
}

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM,
	)

	err := run(ctx, os.Getenv, os.Stdin, os.Stdout)

	stop()

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "reference-csms-load:", err)

		os.Exit(exitFailure)
	}
}

// run loads the stations of input and writes how many there were.
func run(
	ctx context.Context,
	getenv func(string) string,
	input io.Reader,
	output io.Writer,
) error {
	var stations []station

	err := json.NewDecoder(input).Decode(&stations)
	if err != nil {
		return fmt.Errorf("read the stations: %w", err)
	}

	engine, err := engineapi.Dial(engineapi.FromEnvironment(getenv))
	if err != nil {
		return err //nolint:wrapcheck // the error names the setting
	}

	defer func() { _ = engine.Close() }()

	target := loader{
		engine: admin.NewAdministrationServiceClient(engine),
		operator: cmp.Or(
			getenv(envOperatorAPIAddress), defaultOperatorAPIAddress,
		),
	}

	created, err := target.load(ctx, stations)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(
		output, "%d stations created, %d were there already\n",
		created, len(stations)-created,
	)
	if err != nil {
		return fmt.Errorf("write the result: %w", err)
	}

	return nil
}

// load creates the stations and their cards, and returns how many stations
// are new to the engine.
func (l loader) load(ctx context.Context, stations []station) (int, error) {
	var created int

	for _, wanted := range stations {
		isNew, err := l.createStation(ctx, wanted)
		if err != nil {
			return created, fmt.Errorf("station %q: %w", wanted.ID, err)
		}

		if isNew {
			created++
		}

		err = l.acceptCard(ctx, wanted.Card)
		if err != nil {
			return created, fmt.Errorf("card %q: %w", wanted.Card, err)
		}
	}

	return created, nil
}

// createStation adds a station to the engine. It returns false for one that
// the engine already has.
func (l loader) createStation(
	ctx context.Context,
	wanted station,
) (bool, error) {
	request := &admin.CreateStationRequest{
		StationId:          wanted.ID,
		SecurityProfile:    noSecurityProfile,
		AuthorizationKey:   nil,
		CertificateSubject: nil,
		BasicAuthPassword:  nil,
	}

	if wanted.Password != "" {
		request.SecurityProfile = basicAuthProfile
		request.AuthorizationKey = &wanted.Password
	}

	_, err := l.engine.CreateStation(ctx, request)
	if status.Code(err) == codes.AlreadyExists {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("create: %w", err)
	}

	return true, nil
}

// acceptCard puts a card in the token table. An empty card is none.
func (l loader) acceptCard(ctx context.Context, card string) error {
	if card == "" {
		return nil
	}

	body, err := json.Marshal(map[string]string{
		"status": string(token.StatusAccepted),
	})
	if err != nil {
		return fmt.Errorf("encode: %w", err)
	}

	request, err := http.NewRequestWithContext(
		ctx, http.MethodPut,
		"http://"+l.operator+"/tokens/"+url.PathEscape(card),
		bytes.NewReader(body),
	)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}

	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("send: %w", err)
	}

	defer func() { _ = answer.Body.Close() }()

	if answer.StatusCode != http.StatusOK {
		reason, _ := io.ReadAll(io.LimitReader(answer.Body, maxAnswer))

		return fmt.Errorf("%w: %s: %s", errRefused, answer.Status, reason)
	}

	return nil
}
