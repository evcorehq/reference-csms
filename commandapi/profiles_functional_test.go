//go:build !unit && !integration

package commandapi_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp16/command"
	"github.com/evcorehq/reference-csms/commandapi"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// fakeConn is a connection to an engine that keeps the last RPC and answers
// it with answer, in protobuf JSON.
type fakeConn struct {
	grpc.ClientConnInterface

	answer  string
	method  string
	request proto.Message
}

func (f *fakeConn) Invoke(
	_ context.Context,
	method string,
	args, reply any,
	_ ...grpc.CallOption,
) error {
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

	return nil
}

// exchange is one operation: the .req and .conf payloads as the spec writes
// them, and as the Command API holds them, in protobuf JSON.
type exchange struct {
	req, protoReq   string
	conf, protoConf string
}

// exchanges holds the operations of the Reservation, Local Auth List
// Management, Firmware Management and Remote Trigger profiles (OCPP 1.6,
// section 3.3).
func exchanges() map[string]exchange {
	return map[string]exchange{
		"CancelReservation": {
			req:       `{"reservationId":7}`,
			protoReq:  `"reservationId":7`,
			protoConf: `{"status":"CANCEL_RESERVATION_STATUS_REJECTED"}`,
			conf:      `{"status":"Rejected"}`,
		},
		"GetDiagnostics": {
			req: `{"location":"ftp://example.com","retries":2,` +
				`"startTime":"2026-12-21T13:00:00Z"}`,
			protoReq: `"location":"ftp://example.com","retries":2,` +
				`"startTime":"2026-12-21T13:00:00Z"`,
			protoConf: `{"fileName":"cp.log"}`,
			conf:      `{"fileName":"cp.log"}`,
		},
		"GetLocalListVersion": {
			req:       emptyJSON,
			protoReq:  ``,
			protoConf: emptyJSON,
			conf:      `{"listVersion":0}`,
		},
		"ReserveNow": {
			req: `{"connectorId":1,"expiryDate":"2026-12-21T13:00:00Z",` +
				`"idTag":"A","parentIdTag":"P","reservationId":7}`,
			protoReq: `"connectorId":1,"expiryDate":"2026-12-21T13:00:00Z",` +
				`"idTag":"A","parentIdTag":"P","reservationId":7`,
			protoConf: `{"status":"RESERVATION_STATUS_OCCUPIED"}`,
			conf:      `{"status":"Occupied"}`,
		},
		"SendLocalList": {
			req: `{"listVersion":3,"localAuthorizationList":[{"idTag":"A",` +
				`"idTagInfo":{"status":"ConcurrentTx"}},{"idTag":"B"}],` +
				`"updateType":"Differential"}`,
			protoReq: `"listVersion":3,"localAuthorizationList":[{"idTag":` +
				`"A","idTagInfo":{"status":` +
				`"AUTHORIZATION_STATUS_CONCURRENT_TX"}},{"idTag":"B"}],` +
				`"updateType":"UPDATE_TYPE_DIFFERENTIAL"`,
			protoConf: `{"status":"UPDATE_STATUS_VERSION_MISMATCH"}`,
			conf:      `{"status":"VersionMismatch"}`,
		},
		"TriggerMessage": {
			req: `{"requestedMessage":"DiagnosticsStatusNotification"}`,
			protoReq: `"requestedMessage":` +
				`"MESSAGE_TRIGGER_DIAGNOSTICS_STATUS_NOTIFICATION"`,
			protoConf: `{"status":"TRIGGER_MESSAGE_STATUS_NOT_IMPLEMENTED"}`,
			conf:      `{"status":"NotImplemented"}`,
		},
		"UpdateFirmware": {
			req: `{"location":"https://example.com/fw",` +
				`"retrieveDate":"2026-12-21T13:00:00Z"}`,
			protoReq: `"location":"https://example.com/fw",` +
				`"retrieveDate":"2026-12-21T13:00:00Z"`,
			protoConf: emptyJSON,
			conf:      emptyJSON,
		},
	}
}

// Each operation passes its .req to the engine's RPC of the same name, and
// its .conf comes back as the spec writes it.
func TestOtherProfiles(t *testing.T) {
	t.Parallel()

	for action, want := range exchanges() {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			checkExchange(t, action, want)
		})
	}
}

// checkExchange sends the .req of action and checks what the engine got and
// what the API answered.
func checkExchange(t *testing.T, action string, want exchange) {
	t.Helper()

	engine := &fakeConn{
		ClientConnInterface: nil, answer: want.protoConf,
		method: "", request: nil,
	}
	recorder := httptest.NewRecorder()

	commandapi.NewHandler(command.NewCommandServiceClient(engine)).ServeHTTP(
		recorder,
		httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			stationPath+action, strings.NewReader(want.req)),
	)

	body := recorder.Body.String()
	if recorder.Code != http.StatusOK || body != want.conf+newline {
		t.Fatalf("answer = %d %q; want 200 %q", recorder.Code, body, want.conf)
	}

	if engine.method != action {
		t.Errorf("engine got %s; want %s", engine.method, action)
	}

	wantRequest := engine.request.ProtoReflect().New().Interface()

	err := protojson.Unmarshal(
		[]byte(`{`+want.protoReq+`}`), wantRequest,
	)
	if err != nil {
		t.Fatal(err)
	}

	reflected := wantRequest.ProtoReflect()
	reflected.Set(
		reflected.Descriptor().Fields().ByName("station_id"),
		protoreflect.ValueOfString(stationID),
	)

	if !proto.Equal(engine.request, wantRequest) {
		t.Errorf("engine got %v; want %v", engine.request, wantRequest)
	}
}
