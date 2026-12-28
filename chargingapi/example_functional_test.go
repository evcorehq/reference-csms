//go:build !unit && !integration

package chargingapi_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/evcorehq/reference-csms/charging"
	"github.com/evcorehq/reference-csms/chargingapi"
)

// An operator turns the charging profiles of a station off, and sets a limit
// that the station did not report as supported.
func ExampleNewHandler() {
	// New takes the connection to the engine, which this example does not use.
	handler := chargingapi.NewHandler(charging.New(nil))

	for _, setting := range [][2]string{
		{"/stations/CS001/charging-profiles", `{"provide": false}`},
		{"/stations/CS001/transaction-limit", `{"maxEnergy": 10000}`},
	} {
		request := httptest.NewRequestWithContext(
			context.Background(), http.MethodPut, setting[0],
			strings.NewReader(setting[1]),
		)
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, request)
		fmt.Println(answer.Code)
	}
	// Output:
	// 204
	// 409
}
