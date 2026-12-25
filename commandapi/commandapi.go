package commandapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/evcorehq/ocppapi/admin"
	command16 "github.com/evcorehq/ocppapi/ocpp16/command"
	command201 "github.com/evcorehq/ocppapi/ocpp201/command"
	command21 "github.com/evcorehq/ocppapi/ocpp21/command"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// maxBodyBytes is the largest request body the API reads. A SendLocalList of
// 64 KiB holds some hundreds of idTags. An operator sends a longer list as
// one Full update and then Differential updates.
const maxBodyBytes = 64 << 10

// stationIDField is the proto field of every request that holds the
// Charge Point identity. The API sets it from the path.
const stationIDField = "station_id"

// The messages of the errors the API writes itself.
const (
	msgNoAction   = "no such action"
	msgNoRoute    = "no such route"
	msgNotAllowed = "method not allowed"
	msgEngine     = "engine failed"
	msgNoStation  = "no such station"
	// msgNeverConnected is the text for a station whose OCPP version nobody
	// knows yet.
	msgNeverConnected = "the station has not connected yet"
)

// errorBody is the body of every refused request.
type errorBody struct {
	Error string `json:"error"`
}

// operations holds the Command API of each OCPP version, by the WebSocket
// subprotocol of the station.
//
//nolint:gochecknoglobals // a read-only table of generated descriptors
var operations = map[string]protoreflect.MethodDescriptors{
	"ocpp1.6": command16.File_ocppapi_ocpp16_command_v1_command_proto.
		Services().ByName(commandService).Methods(),
	"ocpp2.0.1": command201.File_ocppapi_ocpp201_command_v1_command_proto.
		Services().ByName(commandService).Methods(),
	"ocpp2.1": command21.File_ocppapi_ocpp21_command_v1_command_proto.
		Services().ByName(commandService).Methods(),
}

// commandService is the name of the service of each Command API.
const commandService = "CommandService"

// handler serves the route of the API on one engine.
type handler struct {
	engine   grpc.ClientConnInterface
	stations admin.AdministrationServiceClient
	limits   *limits
	turns    *turns
}

// NewHandler returns an http.Handler that serves the operator commands through
// engine, a connection to the APIs of the engine (package engineapi). It is
// safe for concurrent use.
func NewHandler(engine grpc.ClientConnInterface) http.Handler {
	routes := handler{
		engine:   engine,
		stations: admin.NewAdministrationServiceClient(engine),
		limits:   new(limits),
		turns:    new(turns),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /stations/{id}/commands/{action}", routes.send)
	mux.HandleFunc(
		"/stations/{id}/commands/{action}",
		func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Allow", http.MethodPost)
			writeError(writer, http.StatusMethodNotAllowed, msgNotAllowed)
		},
	)
	mux.HandleFunc("/", func(writer http.ResponseWriter, _ *http.Request) {
		writeError(writer, http.StatusNotFound, msgNoRoute)
	})

	return mux
}

func (h handler) send(writer http.ResponseWriter, request *http.Request) {
	stationID := request.PathValue("id")

	version, err := h.version(request.Context(), stationID)
	if err != nil {
		writeCallError(writer, err)

		return
	}

	operation := findOperation(version, request.PathValue("action"))
	if operation == nil {
		writeError(writer, http.StatusNotFound, msgNoAction)

		return
	}

	message := dynamicpb.NewMessage(operation.Input())

	err = readRequest(writer, request, message)
	if err != nil {
		writeReadError(writer, err)

		return
	}

	field := operation.Input().Fields().ByName(stationIDField)
	message.Set(field, stringValue(stationID))

	done, err := h.turns.wait(request.Context(), stationID)
	if err != nil {
		writeCallError(writer, status.FromContextError(err).Err())

		return
	}
	defer done()

	h.call(
		request.Context(), writer, stationID, operation,
		h.limits.split(stationID, string(operation.Name()), message),
	)
}

// findOperation returns the operation action of an OCPP version, or nil when
// there is none.
//
//nolint:ireturn // a descriptor of protobuf is an interface
func findOperation(version, action string) protoreflect.MethodDescriptor {
	methods, known := operations[version]
	if !known {
		return nil
	}

	return methods.ByName(protoreflect.Name(action))
}

// version returns the subprotocol of the last connection of the station. The
// station has none when it never connected: then no command can reach it.
func (h handler) version(
	ctx context.Context,
	stationID string,
) (string, error) {
	answer, err := h.stations.GetStation(
		ctx, &admin.GetStationRequest{StationId: stationID},
	)
	if err != nil {
		return "", err //nolint:wrapcheck // the caller reads the gRPC code
	}

	version := answer.GetStation().GetSubprotocol()
	if version == "" {
		return "", status.Error(codes.Unavailable, msgNeverConnected)
	}

	return version, nil
}

// call sends each of the messages with the RPC of operation, one after the
// other, and writes the answer of the station: the answers together, when there
// are several. It stops at the first error.
func (h handler) call(
	ctx context.Context,
	writer http.ResponseWriter,
	stationID string,
	operation protoreflect.MethodDescriptor,
	messages []proto.Message,
) {
	answer := dynamicpb.NewMessage(operation.Output())
	method := fmt.Sprintf(
		"/%s/%s", operation.Parent().FullName(), operation.Name(),
	)

	for _, message := range messages {
		part := dynamicpb.NewMessage(operation.Output())

		err := h.engine.Invoke(ctx, method, message, part)
		if err != nil {
			writeCallError(writer, err)

			return
		}

		proto.Merge(answer, part)
	}

	body, err := writeConf(answer)
	if err != nil {
		writeError(writer, http.StatusBadGateway, msgEngine)

		return
	}

	h.limits.learn(stationID, string(operation.Name()), body)
	writeJSON(writer, http.StatusOK, body)
}

// readRequest reads the .req payload of the request body into message.
func readRequest(
	writer http.ResponseWriter,
	request *http.Request,
	message proto.Message,
) error {
	body, err := io.ReadAll(
		http.MaxBytesReader(writer, request.Body, maxBodyBytes),
	)
	if err != nil {
		return fmt.Errorf(bodyError, err)
	}

	return readReq(body, message)
}

// writeReadError answers a body that readRequest refused: 413 when it is
// too large, 400 otherwise.
func writeReadError(writer http.ResponseWriter, err error) {
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		writeError(writer, http.StatusRequestEntityTooLarge, err.Error())

		return
	}

	writeError(writer, http.StatusBadRequest, err.Error())
}

// writeCallError answers an error of the Command API by its gRPC code, as
// the Command API documents them.
func writeCallError(writer http.ResponseWriter, err error) {
	answer, _ := status.FromError(err)

	//nolint:exhaustive // every other code is "engine failed"
	switch answer.Code() {
	case codes.InvalidArgument:
		writeError(writer, http.StatusBadRequest, answer.Message())
	case codes.NotFound:
		writeError(writer, http.StatusNotFound, msgNoStation)
	case codes.FailedPrecondition:
		writeError(writer, http.StatusConflict, answer.Message())
	case codes.Unavailable:
		writeError(writer, http.StatusServiceUnavailable, answer.Message())
	case codes.DeadlineExceeded:
		writeError(writer, http.StatusGatewayTimeout, answer.Message())
	case codes.Aborted:
		writeError(writer, http.StatusBadGateway, answer.Message())
	default:
		writeError(writer, http.StatusBadGateway, msgEngine)
	}
}

func writeError(writer http.ResponseWriter, code int, message string) {
	// A struct of one string always encodes.
	//nolint:errchkjson // see above
	body, _ := json.Marshal(errorBody{Error: message})
	writeJSON(writer, code, body)
}

// writeJSON writes body, which is JSON, as the answer with the status code.
func writeJSON(writer http.ResponseWriter, code int, body []byte) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(code)
	// The client may be gone; the API has nobody to report that to.
	_, _ = writer.Write(append(body, '\n'))
}

// unmarshal and marshal are the protojson options of the API: unknown
// members are refused, and members take the JSON names, which are the
// spec's names. A field the spec requires has no presence in the Command
// API, so EmitDefaultValues writes it even at its zero value (readonly
// false in a KeyValue); an optional field that is not set is left out.
//
//nolint:gochecknoglobals,exhaustruct_v5 // read-only option values
var (
	unmarshal = protojson.UnmarshalOptions{
		AllowPartial:   false,
		DiscardUnknown: false,
		RecursionLimit: 0,
		Resolver:       nil,
	}
	marshal = protojson.MarshalOptions{
		Multiline:         false,
		Indent:            "",
		AllowPartial:      false,
		UseProtoNames:     false,
		UseEnumNumbers:    false,
		EmitUnpopulated:   false,
		EmitDefaultValues: true,
		Resolver:          nil,
	}
)
