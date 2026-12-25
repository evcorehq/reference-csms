//go:build !unit && !integration

package tokenapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/evcorehq/reference-csms/token"
	"github.com/evcorehq/reference-csms/tokenapi"
)

// The paths and bodies of the tests.
const (
	pathTokens = "/tokens"
	pathA      = "/tokens/A"
	emptyJSON  = `{}`
	pathCard   = "/tokens/card-1"
	accepted   = `{"status":"Accepted"}`
	newline    = "\n"
	account    = `{"status":"Accepted","balance":12.50,` +
		`"tariff":{"tariffId":"T1","currency":"EUR"},` +
		`"energyTransfer":["AC_BPT","DC"]}`
	notFound = `{"error":"token not found"}` + newline
)

var errStore = errors.New("store down at db.internal:5432")

// maxBodyBytes is the largest body the API reads, 64 KiB.
const maxBodyBytes = 64 << 10

// failingStore is a token.Store whose every call fails.
type failingStore struct{}

func (failingStore) Get(context.Context, token.ID) (token.Token, error) {
	return token.Token{}, errStore
}

func (failingStore) Put(context.Context, token.Token) error { return errStore }

func (failingStore) Delete(context.Context, token.ID) error { return errStore }

func (failingStore) List(context.Context) ([]token.Token, error) {
	return nil, errStore
}

// request is one request to the API and the answer it must get.
type request struct {
	method, target, body string
	wantCode             int
	wantBody             string
}

// call sends one request to handler and returns the status code, the
// Content-Type and the body.
func call(t *testing.T, handler http.Handler, req request) (int, string) {
	t.Helper()

	sent := httptest.NewRequestWithContext(
		t.Context(), req.method, req.target, strings.NewReader(req.body),
	)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, sent)

	if recorder.Code != http.StatusNoContent &&
		recorder.Header().Get("Content-Type") != "application/json" {
		t.Errorf("%s %s: Content-Type = %q, want application/json",
			req.method, req.target, recorder.Header().Get("Content-Type"))
	}

	return recorder.Code, recorder.Body.String()
}

// tokenJSON is the answer that holds one token.
func tokenJSON(id, status string) string {
	return `{"id":"` + id + `","status":"` + status + `"}` + newline
}

func TestPutGetListDelete(t *testing.T) {
	t.Parallel()

	var tokens token.MemoryStore

	handler := tokenapi.NewHandler(&tokens)

	steps := []request{
		{http.MethodGet, pathTokens, "", http.StatusOK, "[]\n"},
		{
			http.MethodPut, "/tokens/CARD-1", accepted,
			http.StatusOK, tokenJSON("CARD-1", "Accepted"),
		},
		// The id is one percent-encoded path segment.
		{
			http.MethodPut, "/tokens/a%2Fb%20c", `{"status":"Blocked"}`,
			http.StatusOK, tokenJSON("a/b c", "Blocked"),
		},
		{
			http.MethodPut, "/tokens/B", `{"status":"Accepted","groupId":"G"}`,
			http.StatusOK,
			`{"id":"B","status":"Accepted","groupId":"G"}` + newline,
		},
		{http.MethodDelete, "/tokens/b", "", http.StatusNoContent, ""},
		// The account of a driver, for OCPP 2.1.
		{
			http.MethodPut, "/tokens/D", account, http.StatusOK,
			`{"id":"D",` + strings.TrimPrefix(account, "{") + newline,
		},
		{http.MethodDelete, "/tokens/D", "", http.StatusNoContent, ""},
		// idTag is case insensitive (OCPP 1.6 section 7.28): the PUT
		// replaces CARD-1 and keeps the new case.
		{
			http.MethodPut, pathCard, `{"status":"Expired"}`,
			http.StatusOK, tokenJSON("card-1", "Expired"),
		},
		{
			http.MethodGet, "/tokens/CARD-1", "",
			http.StatusOK, tokenJSON("card-1", "Expired"),
		},
		{
			http.MethodGet, pathTokens, "", http.StatusOK,
			`[{"id":"a/b c","status":"Blocked"},` +
				`{"id":"card-1","status":"Expired"}]` + newline,
		},
		{http.MethodDelete, "/tokens/Card-1", "", http.StatusNoContent, ""},
		{http.MethodGet, pathCard, "", http.StatusNotFound, notFound},
		{http.MethodDelete, pathCard, "", http.StatusNotFound, notFound},
	}

	for _, step := range steps {
		code, body := call(t, handler, step)
		if code != step.wantCode || body != step.wantBody {
			t.Fatalf(
				"%s %s = %d %q; want %d %q",
				step.method, step.target, code, body,
				step.wantCode, step.wantBody,
			)
		}
	}
}

func TestRefusedRequests(t *testing.T) {
	t.Parallel()

	var tokens token.MemoryStore

	handler := tokenapi.NewHandler(&tokens)
	tooLong := "/tokens/" + strings.Repeat("x", token.MaxIDLength) + "x"
	tooLarge := accepted + strings.Repeat(" ", maxBodyBytes)
	put := func(target, body string) request {
		return request{
			http.MethodPut, target, body, http.StatusBadRequest, "",
		}
	}

	tests := map[string]request{
		"id not printable ASCII": put("/tokens/caf%C3%A9", accepted),
		"id too long": {
			http.MethodGet, tooLong, "", http.StatusBadRequest, "",
		},
		"status unknown":    put(pathA, `{"status":"ConcurrentTx"}`),
		"status wrong case": put(pathA, `{"status":"accepted"}`),
		"status missing":    put(pathA, emptyJSON),
		"group not ASCII":   put(pathA, `{"status":"Accepted","groupId":"é"}`),
		"body not JSON":     put(pathA, `status=Accepted`),
		"body empty":        put(pathA, ``),
		"unknown member":    put(pathA, `{"status":"Accepted","x":true}`),
		"two JSON values":   put(pathA, accepted+emptyJSON),
		"trailing garbage":  put(pathA, accepted+` x`),
		"body too large": {
			http.MethodPut, pathA, tooLarge,
			http.StatusRequestEntityTooLarge, "",
		},
		"method not allowed on the list": {
			http.MethodPost, pathTokens, emptyJSON,
			http.StatusMethodNotAllowed, "",
		},
		"method not allowed on a token": {
			http.MethodPost, pathA, emptyJSON,
			http.StatusMethodNotAllowed, "",
		},
		"no such route": {
			http.MethodGet, "/stations", "", http.StatusNotFound, "",
		},
	}

	for name, test := range tests {
		code, body := call(t, handler, test)
		if code != test.wantCode {
			t.Errorf("%s: code = %d; want %d (body %q)",
				name, code, test.wantCode, body)
		}
	}

	list, err := tokens.List(t.Context())
	if err != nil || len(list) != len([]token.Token{}) {
		t.Errorf("store after refused requests = %v, %v; want empty", list, err)
	}
}

// The account of a driver is as the spec writes it.
func TestRefusedAccounts(t *testing.T) {
	t.Parallel()

	handler := tokenapi.NewHandler(new(token.MemoryStore))

	for _, member := range []string{
		`"balance":1.1234567`,
		`"tariff":{"tariffId":"T1"}`,
		`"energyTransfer":["steam"]`,
	} {
		code, body := call(t, handler, request{
			http.MethodPut, pathA, `{"status":"Accepted",` + member + `}`,
			http.StatusBadRequest, "",
		})
		if code != http.StatusBadRequest {
			t.Errorf("%s: code = %d; want 400 (body %q)", member, code, body)
		}
	}
}

func TestStoreFails(t *testing.T) {
	t.Parallel()

	handler := tokenapi.NewHandler(failingStore{})
	failed := http.StatusInternalServerError

	requests := []request{
		{http.MethodGet, pathTokens, "", failed, ""},
		{http.MethodGet, pathA, "", failed, ""},
		{http.MethodPut, pathA, accepted, failed, ""},
		{http.MethodDelete, pathA, "", failed, ""},
	}

	for _, req := range requests {
		code, body := call(t, handler, req)

		var answer struct {
			Error string `json:"error"`
		}

		err := json.Unmarshal([]byte(body), &answer)
		if code != req.wantCode || err != nil ||
			answer.Error != "token store failed" {
			t.Errorf("%s %s = %d %q; want 500 with the store hidden",
				req.method, req.target, code, body)
		}
	}
}
