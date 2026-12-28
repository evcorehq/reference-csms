//go:build !unit && !integration

package paymentapi_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/evcorehq/reference-csms/paymentapi"
)

// A driver opens an old QR code. Its one-time password is wrong, so the page
// says so and starts nothing.
func ExampleNewHandler() {
	// A program passes the Payments of package payment. This page needs none.
	handler := paymentapi.NewHandler(nil, "the shared secret")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodGet,
		"/pay/CS001/1/00000000/1", http.NoBody,
	)
	answer := httptest.NewRecorder()
	handler.ServeHTTP(answer, request)

	fmt.Println(answer.Code)
	fmt.Println(strings.Contains(answer.Body.String(), "not valid"))
	// Output:
	// 404
	// true
}
