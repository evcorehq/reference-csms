package contract

import (
	"encoding/base64"
	"strings"
	"sync"

	"github.com/evcorehq/ocppapi/ocpp21/messages"
)

// contracts is how many contracts each EV has.
const contracts = 3

// next is the one contract that an answer gives.
const next = 1

// placeholder stands for the CertificateInstallationRes of a contract
// certificate pool.
const placeholder = "test answer of the reference CSMS, not an EXI message"

// Offers answers the requests for a contract certificate. Build it with
// [NewOffers]. It is safe for concurrent use.
type Offers struct {
	given map[string]int32
	guard sync.Mutex
}

// NewOffers returns an Offers.
func NewOffers() *Offers {
	return &Offers{given: map[string]int32{}, guard: sync.Mutex{}}
}

// Next returns the exiResponse, in base64, for a request of an EV on the
// station, and how many contracts remain. The number is nil when the request
// does not say how many chains the EV takes: only ISO 15118-20 has more than
// one (M01.FR.04 and M01.FR.07). After the last contract it starts again.
func (o *Offers) Next(
	stationID string,
	request *messages.Get15118EVCertificateRequest,
) (string, *int32) {
	exiResponse := base64.StdEncoding.EncodeToString([]byte(placeholder))

	if request.MaximumContractCertificateChains == nil {
		return exiResponse, nil
	}

	o.guard.Lock()
	defer o.guard.Unlock()

	key := strings.ToLower(stationID)
	left := contracts - o.given[key]%contracts - next
	o.given[key] += next

	return exiResponse, &left
}
