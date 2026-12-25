//go:build !unit && !integration

package commandapi_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/ocpp16/command"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/commandapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// The station and the paths of the tests.
const (
	stationID   = "CP 1/A"
	stationPath = "/stations/CP%201%2FA/commands/"
	pathReset   = stationPath + "Reset"
	softReset   = `{"type":"Soft"}`
	emptyJSON   = `{}`
	newline     = "\n"
	// connectorID and chargingProfileID are the ids of
	// TestRemoteStartTransaction.
	connectorID       = 1
	chargingProfileID = 7
	// maxBodyBytes is the largest body the API reads, 64 KiB.
	maxBodyBytes = 64 << 10
)

// The enumeration values of TestRemoteStartTransaction.
const (
	txProfile = types.
			ChargingProfilePurposeType_CHARGING_PROFILE_PURPOSE_TYPE_TX_PROFILE
	absolute = types.
			ChargingProfileKindType_CHARGING_PROFILE_KIND_TYPE_ABSOLUTE
	amperes = types.ChargingRateUnitType_CHARGING_RATE_UNIT_TYPE_A
)

// errNoAnswer reports a fake engine with no answer of the right type.
var errNoAnswer = errors.New("fake engine: no answer of this type")

// The subprotocols of a station.
const (
	ocpp16  = "ocpp1.6"
	ocpp201 = "ocpp2.0.1"
	ocpp21  = "ocpp2.1"
)

// fakeEngine is a connection to an engine whose station uses the subprotocol
// version. It keeps the last command, and answers it with answer, in protobuf
// JSON, and err.
type fakeEngine struct {
	grpc.ClientConnInterface

	request    proto.Message
	err        error
	stationErr error
	version    string
	answer     string
	method     string
}

func (f *fakeEngine) Invoke(
	_ context.Context,
	method string,
	args, reply any,
	_ ...grpc.CallOption,
) error {
	if station, ok := reply.(*admin.GetStationResponse); ok {
		station.Station = new(admin.Station)
		station.Station.Subprotocol = f.version

		return f.stationErr
	}

	request, isRequest := args.(proto.Message)
	answer, isAnswer := reply.(proto.Message)

	if !isRequest || !isAnswer {
		return errNoAnswer
	}

	f.method = path.Base(method)
	f.request = request

	err := protojson.Unmarshal([]byte(f.answer), answer)
	if err != nil {
		return fmt.Errorf("fake engine: %w", err)
	}

	return f.err
}

// newEngine returns a fake engine that answers with answer.
func newEngine(version, answer string) *fakeEngine {
	return &fakeEngine{
		ClientConnInterface: nil,
		request:             nil,
		err:                 nil,
		stationErr:          nil,
		version:             version,
		answer:              answer,
		method:              "",
	}
}

// answering returns a fake engine that answers with answer to the commands of
// an OCPP 1.6 station.
func answering(t *testing.T, answer proto.Message) *fakeEngine {
	t.Helper()

	text, err := protojson.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}

	return newEngine(ocpp16, string(text))
}

// wantRequest checks that the engine got a message with the content of want.
func wantRequest(t *testing.T, engine *fakeEngine, want proto.Message) {
	t.Helper()

	got := want.ProtoReflect().New().Interface()

	encoded, err := proto.Marshal(engine.request)
	if err == nil {
		err = proto.Unmarshal(encoded, got)
	}

	if err != nil || !proto.Equal(got, want) {
		t.Errorf("engine got %v, %v; want %v", got, err, want)
	}
}

// post sends POST target with body to a handler on engine and returns the
// status code and the body of the answer.
func post(
	t *testing.T,
	engine *fakeEngine,
	method, target, body string,
) (int, string) {
	t.Helper()

	return serve(t, commandapi.NewHandler(engine), method, target, body)
}

// serve sends the request method target with body to handler and returns the
// status code and the body of the answer.
func serve(
	t *testing.T,
	handler http.Handler,
	method, target, body string,
) (int, string) {
	t.Helper()

	request := httptest.NewRequestWithContext(
		t.Context(), method, target, strings.NewReader(body),
	)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Errorf("%s %s: Content-Type = %q, want application/json",
			method, target, recorder.Header().Get("Content-Type"))
	}

	return recorder.Code, recorder.Body.String()
}

// Reset.req and Reset.conf (OCPP 1.6 sections 6.37 and 6.38): the spec's
// enumeration values on the wire, the proto values to the engine.
func TestReset(t *testing.T) {
	t.Parallel()

	engine := answering(t, &command.ResetResponse{
		Status: command.ResetStatus_RESET_STATUS_ACCEPTED,
	})

	code, body := post(t, engine, http.MethodPost, pathReset, softReset)
	if code != http.StatusOK || body != `{"status":"Accepted"}`+newline {
		t.Fatalf("POST Reset = %d %q; want 200 Accepted", code, body)
	}

	wantRequest(t, engine, &command.ResetRequest{
		StationId: stationID,
		Type:      command.ResetType_RESET_TYPE_SOFT,
	})
}

// RemoteStartTransaction.req with a charging profile (OCPP 1.6 sections
// 6.33 and 7.7): nested enumerations, and decimals kept digit for digit.
func TestRemoteStartTransaction(t *testing.T) {
	t.Parallel()

	engine := answering(t, &command.RemoteStartTransactionResponse{
		Status: command.RemoteStartStopStatus_REMOTE_START_STOP_STATUS_REJECTED,
	})

	payload := `{"connectorId":1,"idTag":"04A2B3C4","chargingProfile":{` +
		`"chargingProfileId":7,"stackLevel":0,` +
		`"chargingProfilePurpose":"TxProfile",` +
		`"chargingProfileKind":"Absolute","chargingSchedule":{` +
		`"chargingRateUnit":"A","minChargingRate":6.1,` +
		`"chargingSchedulePeriod":[{"startPeriod":0,"limit":16.25}]}}}`

	code, body := post(t, engine, http.MethodPost,
		stationPath+"RemoteStartTransaction", payload)
	if code != http.StatusOK || body != `{"status":"Rejected"}`+newline {
		t.Fatalf("POST RemoteStartTransaction = %d %q", code, body)
	}

	connector := int32(connectorID)
	minRate := "6.1"
	//nolint:exhaustruct_v5 // the fields the payload sets; the rest is zero
	want := &command.RemoteStartTransactionRequest{
		StationId:   stationID,
		ConnectorId: &connector,
		IdTag:       "04A2B3C4",
		ChargingProfile: &types.ChargingProfile{
			ChargingProfileId:      chargingProfileID,
			ChargingProfilePurpose: txProfile,
			ChargingProfileKind:    absolute,
			ChargingSchedule: &types.ChargingSchedule{
				ChargingRateUnit: amperes,
				MinChargingRate:  &minRate,
				ChargingSchedulePeriod: []*types.ChargingSchedulePeriod{
					{Limit: "16.25"},
				},
			},
		},
	}

	wantRequest(t, engine, want)
}

// GetConfiguration.conf (OCPP 1.6 sections 6.24 and 7.18): lists and
// nested messages come back with the spec's member names, and the required
// readonly is there even when false.
func TestGetConfiguration(t *testing.T) {
	t.Parallel()

	value := "60"
	engine := answering(t, &command.GetConfigurationResponse{
		ConfigurationKey: []*command.KeyValue{
			{Key: "HeartbeatInterval", Readonly: false, Value: &value},
		},
		UnknownKey: []string{"Foo"},
	})

	code, body := post(t, engine, http.MethodPost,
		stationPath+"GetConfiguration", `{"key":["HeartbeatInterval","Foo"]}`)

	want := `{"configurationKey":[{"key":"HeartbeatInterval",` +
		`"readonly":false,"value":"60"}],` +
		`"unknownKey":["Foo"]}` + newline
	if code != http.StatusOK || body != want {
		t.Fatalf("POST GetConfiguration = %d %q; want 200 %q",
			code, body, want)
	}
}

// UnlockConnector.conf (OCPP 1.6 section 6.52): a status of two words.
func TestUnlockConnector(t *testing.T) {
	t.Parallel()

	engine := answering(t, &command.UnlockConnectorResponse{
		Status: command.UnlockStatus_UNLOCK_STATUS_UNLOCK_FAILED,
	})

	code, body := post(t, engine, http.MethodPost,
		stationPath+"UnlockConnector", `{"connectorId":1}`)
	if code != http.StatusOK || body != `{"status":"UnlockFailed"}`+newline {
		t.Fatalf("POST UnlockConnector = %d %q", code, body)
	}
}

// refused is a request the API must refuse with wantCode.
type refused struct {
	method, target, body string
	wantCode             int
}

// badReset is a Reset request with body that the API must refuse with 400.
func badReset(body string) refused {
	return refused{http.MethodPost, pathReset, body, http.StatusBadRequest}
}

// refusedRequests returns the requests the API must refuse, by name.
func refusedRequests() map[string]refused {
	tooLarge := `{"type":"Soft","x":"` + strings.Repeat(
		"x",
		maxBodyBytes,
	) + `"}`

	return map[string]refused{
		"unknown action": {
			http.MethodPost, stationPath + "BootNotification", emptyJSON,
			http.StatusNotFound,
		},
		"no such route": {
			http.MethodPost, "/stations", emptyJSON, http.StatusNotFound,
		},
		"method not allowed": {
			http.MethodGet, pathReset, "", http.StatusMethodNotAllowed,
		},
		"body not JSON":   badReset("type=Soft"),
		"body not object": badReset(`["Soft"]`),
		"two values":      badReset(softReset + emptyJSON),
		"unknown member":  badReset(`{"type":"Soft","x":true}`),
		"unknown enum":    badReset(`{"type":"Medium"}`),
		// The spec's enumerations are exact strings (OCPP 1.6 section
		// 7.40, ResetType: Hard, Soft).
		"enum case":       badReset(`{"type":"soft"}`),
		"enum punct":      badReset(`{"type":"So-ft"}`),
		"enum zero value": badReset(`{"type":"Unspecified"}`),
		"station in body": badReset(`{"stationId":"CP2","type":"Soft"}`),
		"station by proto name": badReset(
			`{"station_id":"CP2","type":"Soft"}`,
		),
		"body too large": {
			http.MethodPost, pathReset, tooLarge,
			http.StatusRequestEntityTooLarge,
		},
	}
}

func TestRefusedRequests(t *testing.T) {
	t.Parallel()

	for name, test := range refusedRequests() {
		engine := answering(t, &command.ResetResponse{
			Status: command.ResetStatus_RESET_STATUS_ACCEPTED,
		})

		code, body := post(t, engine, test.method, test.target, test.body)
		if code != test.wantCode {
			t.Errorf("%s: code = %d %q; want %d",
				name, code, body, test.wantCode)
		}

		if engine.request != nil {
			t.Errorf("%s: the engine got %v; want nothing sent",
				name, engine.request)
		}
	}
}

// A .conf with an enumeration at its proto zero value would come out as
// "Unspecified", which no spec enumeration has: the API answers 502.
func TestUnsetEnumInConf(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // Status left unset on purpose
	engine := answering(t, &command.ResetResponse{})

	code, body := post(t, engine, http.MethodPost, pathReset, softReset)
	if code != http.StatusBadGateway || strings.Contains(body, "Unspecified") {
		t.Fatalf(
			"POST Reset with an unset status = %d %q; want 502",
			code,
			body,
		)
	}
}

// The errors of the Command API (package command) become HTTP codes.
func TestEngineErrors(t *testing.T) {
	t.Parallel()

	tests := map[codes.Code]int{
		codes.InvalidArgument:    http.StatusBadRequest,
		codes.FailedPrecondition: http.StatusConflict,
		codes.Unavailable:        http.StatusServiceUnavailable,
		codes.DeadlineExceeded:   http.StatusGatewayTimeout,
		codes.Aborted:            http.StatusBadGateway,
		codes.Internal:           http.StatusBadGateway,
	}

	for grpcCode, want := range tests {
		engine := newEngine(ocpp16, emptyJSON)
		engine.err = status.Error(grpcCode, "engine says no")

		code, body := post(t, engine, http.MethodPost, pathReset, softReset)
		if code != want || !strings.Contains(body, `"error":`) {
			t.Errorf(
				"gRPC %v: answer = %d %q; want %d",
				grpcCode,
				code,
				body,
				want,
			)
		}
	}
}

// The version of a station comes from the engine. A station that the engine
// does not know, or that never connected, gets no command.
func TestStationVersion(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		err     error
		version string
		want    int
	}{
		"unknown station": {
			err:     status.Error(codes.NotFound, "none"),
			version: "", want: http.StatusNotFound,
		},
		"engine away": {
			err:     status.Error(codes.Unavailable, "away"),
			version: "", want: http.StatusServiceUnavailable,
		},
		"never connected": {
			err: nil, version: "", want: http.StatusServiceUnavailable,
		},
		"other version": {
			err: nil, version: "ocpp9", want: http.StatusNotFound,
		},
	} {
		engine := newEngine(test.version, emptyJSON)
		engine.stationErr = test.err

		code, body := post(t, engine, http.MethodPost, pathReset, softReset)
		if code != test.want || engine.request != nil {
			t.Errorf("%s: answer = %d %q; want %d and no command",
				name, code, body, test.want)
		}
	}
}
