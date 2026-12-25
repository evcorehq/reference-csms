package commandapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/evcorehq/ocppapi/ocpp16/command"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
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
)

// errWrongRequest reports a request of another type than the RPC's. It
// cannot happen: each rpc builds its own request.
var errWrongRequest = errors.New("commandapi: request of the wrong type")

// errorBody is the body of every refused request.
type errorBody struct {
	Error string `json:"error"`
}

// rpc is one operation of the Command API.
type rpc struct {
	// newRequest returns an empty request message.
	newRequest func() proto.Message
	// call sends request through client.
	call func(
		ctx context.Context,
		client command.CommandServiceClient,
		request proto.Message,
	) (proto.Message, error)
}

// newRPC returns the rpc of method, a method of
// command.CommandServiceClient.
func newRPC[
	Message any,
	Request interface {
		*Message
		proto.Message
	},
	Response proto.Message,
](
	method func(
		command.CommandServiceClient,
		context.Context,
		Request,
		...grpc.CallOption,
	) (Response, error),
) rpc {
	return rpc{
		newRequest: func() proto.Message { return Request(new(Message)) },
		call: func(
			ctx context.Context,
			client command.CommandServiceClient,
			request proto.Message,
		) (proto.Message, error) {
			typed, ok := request.(Request)
			if !ok {
				return nil, errWrongRequest
			}

			return method(client, ctx, typed)
		},
	}
}

// rpcs returns the operations of the API by the spec's action name.
func rpcs() map[string]rpc {
	type client = command.CommandServiceClient

	return map[string]rpc{
		"CancelReservation":          newRPC(client.CancelReservation),
		"CertificateSigned":          newRPC(client.CertificateSigned),
		"ChangeAvailability":         newRPC(client.ChangeAvailability),
		"ChangeConfiguration":        newRPC(client.ChangeConfiguration),
		"ClearCache":                 newRPC(client.ClearCache),
		"ClearChargingProfile":       newRPC(client.ClearChargingProfile),
		"DataTransfer":               newRPC(client.DataTransfer),
		"DeleteCertificate":          newRPC(client.DeleteCertificate),
		"ExtendedTriggerMessage":     newRPC(client.ExtendedTriggerMessage),
		"GetCompositeSchedule":       newRPC(client.GetCompositeSchedule),
		"GetConfiguration":           newRPC(client.GetConfiguration),
		"GetDiagnostics":             newRPC(client.GetDiagnostics),
		"GetInstalledCertificateIds": newRPC(client.GetInstalledCertificateIds),
		"GetLocalListVersion":        newRPC(client.GetLocalListVersion),
		"GetLog":                     newRPC(client.GetLog),
		"InstallCertificate":         newRPC(client.InstallCertificate),
		"RemoteStartTransaction":     newRPC(client.RemoteStartTransaction),
		"RemoteStopTransaction":      newRPC(client.RemoteStopTransaction),
		"ReserveNow":                 newRPC(client.ReserveNow),
		"Reset":                      newRPC(client.Reset),
		"SendLocalList":              newRPC(client.SendLocalList),
		"SetChargingProfile":         newRPC(client.SetChargingProfile),
		"SignedUpdateFirmware":       newRPC(client.SignedUpdateFirmware),
		"TriggerMessage":             newRPC(client.TriggerMessage),
		"UnlockConnector":            newRPC(client.UnlockConnector),
		"UpdateFirmware":             newRPC(client.UpdateFirmware),
	}
}

// handler serves the route of the API on one Command API client.
type handler struct {
	client command.CommandServiceClient
	rpcs   map[string]rpc
}

// NewHandler returns an http.Handler that serves the operator commands
// through client, the engine's OCPP 1.6 Command API. It is safe for
// concurrent use.
func NewHandler(client command.CommandServiceClient) http.Handler {
	routes := handler{client: client, rpcs: rpcs()}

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
	operation, ok := h.rpcs[request.PathValue("action")]
	if !ok {
		writeError(writer, http.StatusNotFound, msgNoAction)

		return
	}

	message := operation.newRequest()

	err := readRequest(writer, request, message)
	if err != nil {
		writeReadError(writer, err)

		return
	}

	field := message.ProtoReflect().Descriptor().Fields().ByName(stationIDField)
	message.ProtoReflect().Set(field, stringValue(request.PathValue("id")))

	answer, err := operation.call(request.Context(), h.client, message)
	if err != nil {
		writeCallError(writer, err)

		return
	}

	body, err := writeConf(answer)
	if err != nil {
		writeError(writer, http.StatusBadGateway, msgEngine)

		return
	}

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
