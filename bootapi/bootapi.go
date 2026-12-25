package bootapi

import (
	"net/http"

	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/internal/httpjson"
)

// Path is the pattern of the route, as [http.ServeMux] takes it.
const Path = "/stations/{id}/boot-notification"

// msgStoreFailed is the error of a store that fails. It names no cause, which
// could hold the address of the database.
const msgStoreFailed = "boot store failed"

// Answer is a boot answer as the API reads and writes it in JSON.
type Answer struct {
	// Status is the registration status: Accepted, Pending or Rejected.
	Status string `json:"status"`
	// Interval is the interval in seconds.
	Interval int32 `json:"interval"`
}

type handler struct {
	answers boot.Store
}

// NewHandler returns an http.Handler that serves the route [Path] on answers.
// It is safe for concurrent use when answers is.
func NewHandler(answers boot.Store) http.Handler {
	routes := handler{answers: answers}

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+Path, routes.get)
	mux.HandleFunc("PUT "+Path, routes.put)
	mux.Handle(Path, httpjson.NotAllowed("GET, HEAD, PUT"))

	return mux
}

func (h handler) get(writer http.ResponseWriter, request *http.Request) {
	answer, err := h.answers.Get(request.Context(), request.PathValue("id"))
	write(writer, answer, err)
}

func (h handler) put(writer http.ResponseWriter, request *http.Request) {
	var body Answer
	if !httpjson.Read(writer, request, &body) {
		return
	}

	answer, err := boot.NewAnswer(body.Status, body.Interval)
	if err != nil {
		httpjson.Error(writer, http.StatusBadRequest, err.Error())

		return
	}

	err = h.answers.Put(request.Context(), request.PathValue("id"), answer)
	write(writer, answer, err)
}

// write writes answer, or 500 when the store failed with err.
func write(writer http.ResponseWriter, answer boot.Answer, err error) {
	if err != nil {
		httpjson.Error(
			writer, http.StatusInternalServerError, msgStoreFailed,
		)

		return
	}

	httpjson.Write(writer, http.StatusOK, Answer{
		Status: string(answer.Status), Interval: answer.Interval,
	})
}
