package chargingapi

import (
	"encoding/json"
	"net/http"

	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/internal/httpjson"
	"github.com/evcorehq/reference-csms/internal/specjson"
)

// The patterns of the routes, as [http.ServeMux] takes them.
const (
	// LimitPath is the route of the transaction limit.
	LimitPath = "/stations/{id}/transaction-limit"
	// ProfilesPath is the route that turns the charging profiles on and off.
	ProfilesPath = "/stations/{id}/charging-profiles"
)

// Sessions takes the settings of the operator. A charging.Sessions is one.
type Sessions interface {
	// SetLimit sets the limit of the transaction on the station. It returns an
	// error when the station does not support the limit.
	SetLimit(stationID string, limit *types.TransactionLimitType) error
	// ProvideProfiles turns the charging profiles on or off.
	ProvideProfiles(stationID string, provide bool)
}

type handler struct {
	sessions Sessions
}

// NewHandler returns an http.Handler that serves [LimitPath] and [ProfilesPath]
// on sessions. It is safe for concurrent use when sessions is.
func NewHandler(sessions Sessions) http.Handler {
	routes := handler{sessions: sessions}

	mux := http.NewServeMux()
	mux.HandleFunc("PUT "+LimitPath, routes.putLimit)
	mux.Handle(LimitPath, httpjson.NotAllowed(http.MethodPut))
	mux.HandleFunc("PUT "+ProfilesPath, routes.putProfiles)
	mux.Handle(ProfilesPath, httpjson.NotAllowed(http.MethodPut))

	return mux
}

func (h handler) putLimit(writer http.ResponseWriter, request *http.Request) {
	var body json.RawMessage
	if !httpjson.Read(writer, request, &body) {
		return
	}

	limit := new(types.TransactionLimitType)

	err := specjson.Read(body, limit)
	if err == nil {
		err = specjson.CheckLimit(limit)
	}

	if err != nil {
		httpjson.Error(writer, http.StatusBadRequest, err.Error())

		return
	}

	err = h.sessions.SetLimit(request.PathValue("id"), limit)
	if err != nil {
		httpjson.Error(writer, http.StatusConflict, err.Error())

		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

func (h handler) putProfiles(
	writer http.ResponseWriter,
	request *http.Request,
) {
	var body struct {
		Provide *bool `json:"provide"`
	}

	if !httpjson.Read(writer, request, &body) {
		return
	}

	if body.Provide == nil {
		httpjson.Error(writer, http.StatusBadRequest,
			"body: member provide is missing")

		return
	}

	h.sessions.ProvideProfiles(request.PathValue("id"), *body.Provide)
	writer.WriteHeader(http.StatusNoContent)
}
