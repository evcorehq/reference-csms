//go:build !unit && !integration

package tokenapi_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/evcorehq/reference-csms/token"
	"github.com/evcorehq/reference-csms/tokenapi"
)

// send sends one request and prints the answer's body.
func send(ctx context.Context, method, url, body string) {
	request, err := http.NewRequestWithContext(
		ctx, method, url, strings.NewReader(body),
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		fmt.Println(err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	answer, _ := io.ReadAll(response.Body)
	fmt.Print(string(answer))
}

// The operator provisions a card, then reads the token table.
func ExampleNewHandler() {
	ctx := context.Background()

	var tokens token.MemoryStore

	server := httptest.NewServer(tokenapi.NewHandler(&tokens))
	defer server.Close()

	send(ctx, http.MethodPut, server.URL+"/tokens/CARD-1",
		`{"status":"Accepted"}`)
	send(ctx, http.MethodGet, server.URL+"/tokens", "")
	// Output:
	// {"id":"CARD-1","status":"Accepted"}
	// [{"id":"CARD-1","status":"Accepted"}]
}
