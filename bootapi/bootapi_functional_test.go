//go:build !unit && !integration

package bootapi_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/bootapi"
)

const (
	path    = "/stations/CS%201/boot-notification"
	pending = `{"status":"Pending","interval":5}`
)

// maxBodyBytes is the largest body the API reads, 64 KiB.
const maxBodyBytes = 64 << 10

var errStore = errors.New("store down at db.internal:5432")

// failingStore is a boot.Store whose every call fails.
type failingStore struct{}

func (failingStore) Get(context.Context, string) (boot.Answer, error) {
	return boot.Answer{}, errStore
}

func (failingStore) Put(context.Context, string, boot.Answer) error {
	return errStore
}

// call sends one request to an API on answers.
func call(
	ctx context.Context, answers boot.Store, method, body string,
) (int, string) {
	recorder := httptest.NewRecorder()

	bootapi.NewHandler(answers).ServeHTTP(
		recorder, httptest.NewRequestWithContext(
			ctx, method, path, strings.NewReader(body),
		),
	)

	return recorder.Code, strings.TrimSpace(recorder.Body.String())
}

// The operator holds a station: it gets Pending when it boots.
func ExampleNewHandler() {
	var answers boot.MemoryStore

	ctx := context.Background()

	fmt.Println(call(ctx, &answers, http.MethodGet, ""))
	fmt.Println(call(ctx, &answers, http.MethodPut,
		`{"status":"Pending","interval":5}`))

	answer, _ := answers.Get(ctx, "CS 1")
	fmt.Println(answer.Status, answer.Interval)
	// Output:
	// 200 {"status":"Accepted","interval":60}
	// 200 {"status":"Pending","interval":5}
	// Pending 5
}

func TestRefusedRequests(t *testing.T) {
	t.Parallel()

	tooLarge := pending + strings.Repeat(" ", maxBodyBytes)

	for name, test := range map[string]struct {
		store        boot.Store
		method, body string
		want         int
	}{
		"status": {
			nil, http.MethodPut, `{"status":"Maybe"}`,
			http.StatusBadRequest,
		},
		"interval": {
			nil, http.MethodPut, `{"status":"Pending","interval":-1}`,
			http.StatusBadRequest,
		},
		"member": {
			nil, http.MethodPut, `{"state":"Pending"}`,
			http.StatusBadRequest,
		},
		"two": {
			nil, http.MethodPut, pending + pending,
			http.StatusBadRequest,
		},
		"too large": {
			nil, http.MethodPut, tooLarge,
			http.StatusRequestEntityTooLarge,
		},
		"method": {nil, http.MethodDelete, "", http.StatusMethodNotAllowed},
		"get": {
			failingStore{},
			http.MethodGet, "",
			http.StatusInternalServerError,
		},
		"put": {
			failingStore{},
			http.MethodPut, pending,
			http.StatusInternalServerError,
		},
	} {
		code, body := call(t.Context(), test.store, test.method, test.body)
		if code != test.want || !strings.HasPrefix(body, `{"error":"`) {
			t.Errorf("%s = %d %s; want %d", name, code, body, test.want)
		}

		if strings.Contains(body, "db.internal") {
			t.Errorf("%s: the answer %s names the database", name, body)
		}
	}
}
