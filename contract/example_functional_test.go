//go:build !unit && !integration

package contract_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/reference-csms/contract"
)

// An EV with two contracts asks for them one after the other (use case M01).
func ExampleProvider_Next() {
	const answer = `{"access_token": "token", "CCPResponse": {"emaidContent": [
		{"messageDef": {"certificateInstallationRes": "gAE="}},
		{"messageDef": {"certificateInstallationRes": "gAI="}}]}}`

	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(writer, answer)
		},
	))
	defer server.Close()

	chains := int32(10)
	request := new(messages.Get15118EVCertificateRequest)
	request.MaximumContractCertificateChains = &chains

	provider := contract.NewProvider(server.URL)

	for range 2 {
		exi, remaining, err := provider.Next(
			context.Background(), "CS001", request,
		)
		if err != nil {
			fmt.Println(err)

			return
		}

		fmt.Println(exi, *remaining)
	}
	// Output:
	// gAE= 1
	// gAI= 0
}
