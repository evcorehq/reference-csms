package tokenapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/evcorehq/reference-csms/token"
)

// maxBodyBytes is the largest request body the API reads. A PUT body holds
// one status, so 1 KiB is far more than it needs.
const maxBodyBytes = 1 << 10

// Token is a token as the API reads and writes it in JSON.
type Token struct {
	// ID is the identifier the driver presents.
	ID string `json:"id"`
	// Status is the authorization status: Accepted, Blocked, Expired or
	// Invalid.
	Status string `json:"status"`
}

// putBody is the body of PUT /tokens/{id}.
type putBody struct {
	Status string `json:"status"`
}

// errorBody is the body of every refused request.
type errorBody struct {
	Error string `json:"error"`
}

// The messages of the errors the API writes itself.
const (
	msgStoreFailed = "token store failed"
	msgNotFound    = "token not found"
	msgNoRoute     = "no such route"
	msgNotAllowed  = "method not allowed"
)

// handler serves the routes of the token API on one token.Store.
type handler struct {
	tokens token.Store
}

// NewHandler returns an http.Handler that serves the token API on tokens.
// It is safe for concurrent use when tokens is.
func NewHandler(tokens token.Store) http.Handler {
	routes := handler{tokens: tokens}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /tokens", routes.list)
	mux.HandleFunc("GET /tokens/{id}", routes.get)
	mux.HandleFunc("PUT /tokens/{id}", routes.put)
	mux.HandleFunc("DELETE /tokens/{id}", routes.remove)
	// The patterns with no method catch the methods a route does not
	// have, and "/" every other path, so those answers are JSON too.
	mux.Handle("/tokens", notAllowed("GET, HEAD"))
	mux.Handle("/tokens/{id}", notAllowed("DELETE, GET, HEAD, PUT"))
	mux.HandleFunc("/", func(writer http.ResponseWriter, _ *http.Request) {
		writeError(writer, http.StatusNotFound, msgNoRoute)
	})

	return mux
}

// notAllowed answers 405 with the methods of the route in allow.
func notAllowed(allow string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Allow", allow)
		writeError(writer, http.StatusMethodNotAllowed, msgNotAllowed)
	}
}

func (h handler) list(writer http.ResponseWriter, request *http.Request) {
	tokens, err := h.tokens.List(request.Context())
	if err != nil {
		writeError(writer, http.StatusInternalServerError, msgStoreFailed)

		return
	}

	body := []Token{}
	for _, tok := range tokens {
		body = append(body, fromToken(tok))
	}

	writeJSON(writer, http.StatusOK, body)
}

func (h handler) get(writer http.ResponseWriter, request *http.Request) {
	tokenID, ok := pathID(writer, request)
	if !ok {
		return
	}

	found, err := h.tokens.Get(request.Context(), tokenID)
	if !h.storeOK(writer, err) {
		return
	}

	writeJSON(writer, http.StatusOK, fromToken(found))
}

func (h handler) put(writer http.ResponseWriter, request *http.Request) {
	tokenID, idOK := pathID(writer, request)
	if !idOK {
		return
	}

	var body putBody

	status, statusOK := readStatus(writer, request, &body)
	if !statusOK {
		return
	}

	tok := token.Token{ID: tokenID, Status: status}

	err := h.tokens.Put(request.Context(), tok)
	if !h.storeOK(writer, err) {
		return
	}

	writeJSON(writer, http.StatusOK, fromToken(tok))
}

func (h handler) remove(writer http.ResponseWriter, request *http.Request) {
	tokenID, ok := pathID(writer, request)
	if !ok {
		return
	}

	err := h.tokens.Delete(request.Context(), tokenID)
	if !h.storeOK(writer, err) {
		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

// storeOK writes the answer to a failed store call and reports whether err
// is nil.
func (handler) storeOK(writer http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, token.ErrNotFound):
		writeError(writer, http.StatusNotFound, msgNotFound)
	default:
		writeError(writer, http.StatusInternalServerError, msgStoreFailed)
	}

	return false
}

// pathID reads the id of the path. On an invalid id it writes 400 and
// returns false.
func pathID(
	writer http.ResponseWriter,
	request *http.Request,
) (token.ID, bool) {
	tokenID, err := token.NewID(request.PathValue("id"))
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())

		return "", false
	}

	return tokenID, true
}

// readStatus decodes the body of a PUT into body and returns its status.
// On a bad body it writes 400 or 413 and returns false.
func readStatus(
	writer http.ResponseWriter,
	request *http.Request,
	body *putBody,
) (token.Status, bool) {
	err := decodeBody(writer, request, body)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		writeError(writer, http.StatusRequestEntityTooLarge, err.Error())

		return "", false
	}

	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())

		return "", false
	}

	status, err := token.NewStatus(body.Status)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())

		return "", false
	}

	return status, true
}

// decodeBody decodes the request body into body. The body must hold one
// JSON object with no unknown member and nothing after it, in at most
// maxBodyBytes.
func decodeBody(
	writer http.ResponseWriter,
	request *http.Request,
	body *putBody,
) error {
	decoder := json.NewDecoder(
		http.MaxBytesReader(writer, request.Body, maxBodyBytes),
	)
	decoder.DisallowUnknownFields()

	err := decoder.Decode(body)
	if err != nil {
		return fmt.Errorf("body: %w", err)
	}

	_, err = decoder.Token()
	if errors.Is(err, io.EOF) {
		return nil
	}

	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return fmt.Errorf("body: %w", err)
	}

	return errTrailingData
}

// errTrailingData reports a body with more than one JSON value.
var errTrailingData = errors.New("body: data after the JSON object")

func fromToken(tok token.Token) Token {
	return Token{ID: tok.ID.String(), Status: tok.Status.String()}
}

func writeError(writer http.ResponseWriter, code int, message string) {
	writeJSON(writer, code, errorBody{Error: message})
}

// writeJSON writes body as the JSON answer with the status code. The
// types it writes, Token, []Token and errorBody, always encode.
func writeJSON[Body Token | []Token | errorBody](
	writer http.ResponseWriter,
	code int,
	body Body,
) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(code)
	// The client may be gone; the API has nobody to report that to.
	_ = json.NewEncoder(writer).Encode(body) //nolint:errchkjson // see above
}
