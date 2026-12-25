//go:build !functional && !integration

package contract_test

import (
	"fmt"

	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/reference-csms/contract"
)

// An EV with three contracts asks for them one after the other (use case M01).
func ExampleOffers_Next() {
	chains := int32(10)
	request := new(messages.Get15118EVCertificateRequest)
	request.MaximumContractCertificateChains = &chains

	offers := contract.NewOffers()

	for range 3 {
		_, remaining := offers.Next("CS001", request)
		fmt.Println(*remaining)
	}
	// Output:
	// 2
	// 1
	// 0
}
