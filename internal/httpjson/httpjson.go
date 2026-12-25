// Package httpjson reads and writes the JSON bodies of the HTTP API of the
// reference CSMS.
package httpjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// maxBodyBytes is the largest body that [Read] reads. The bodies hold one or
// two short members, so 1 KiB is far more than they need.
const maxBodyBytes = 1 << 10

// bodyError is the format of an error in the body.
const bodyError = "body: %w"

// errTrailingData reports a body with more than one JSON value.
var errTrailingData = errors.New("body: data after the JSON object")

// errorBody is the body of every refused request.
type errorBody struct {
	Error string `json:"error"`
}

// Read decodes the request body into target. The body must hold one JSON
// object with no unknown member and nothing after it, in at most 1 KiB. For any
// other body Read writes the answer, 400 or 413, and returns false.
func Read(
	writer http.ResponseWriter,
	request *http.Request,
	target any,
) bool {
	err := decode(writer, request, target)
	if err == nil {
		return true
	}

	code := http.StatusBadRequest
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		code = http.StatusRequestEntityTooLarge
	}

	Error(writer, code, err.Error())

	return false
}

func decode(
	writer http.ResponseWriter,
	request *http.Request,
	target any,
) error {
	decoder := json.NewDecoder(
		http.MaxBytesReader(writer, request.Body, maxBodyBytes),
	)
	decoder.DisallowUnknownFields()

	err := decoder.Decode(target)
	if err != nil {
		return fmt.Errorf(bodyError, err)
	}

	_, err = decoder.Token()
	if errors.Is(err, io.EOF) {
		return nil
	}

	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return fmt.Errorf(bodyError, err)
	}

	return errTrailingData
}

// Error writes a refused request: the status code and {"error": message}.
func Error(writer http.ResponseWriter, code int, message string) {
	Write(writer, code, errorBody{Error: message})
}

// NotAllowed answers 405 with the methods of the route in allow.
func NotAllowed(allow string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Allow", allow)
		Error(writer, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// Write writes body as the JSON answer with the status code. The body must be
// of a type that always encodes, such as a struct of strings and numbers.
func Write(writer http.ResponseWriter, code int, body any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(code)
	// The client may be gone; the API has nobody to report that to.
	_ = json.NewEncoder(writer).Encode(body) //nolint:errchkjson // see above
}
