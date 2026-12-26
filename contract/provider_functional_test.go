//go:build !unit && !integration

package contract_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/reference-csms/contract"
)

const (
	exiRequest = "gJgCAQ=="
	station    = "CS001"
	firstEXI   = "one"
	namespace  = "urn:iso:15118:2:2013:MsgDef"
)

// contractServer plays a contract certificate provider. It gives a new token
// for each request to /token, and takes only the last one.
type contractServer struct {
	// answer is the body of the answer with the contracts.
	answer string
	// status is the HTTP status of that answer. Zero means 200.
	status int
	tokens atomic.Int32
}

func (s *contractServer) ServeHTTP(
	writer http.ResponseWriter, request *http.Request,
) {
	if request.URL.Path == "/token" {
		if request.PostFormValue("grant_type") != "client_credentials" {
			writer.WriteHeader(http.StatusBadRequest)

			return
		}

		_, _ = fmt.Fprintf(
			writer, `{"access_token": "token-%d"}`, s.tokens.Add(1),
		)

		return
	}

	want := fmt.Sprintf("Bearer token-%d", s.tokens.Load())
	if request.Header.Get("Authorization") != want {
		writer.WriteHeader(http.StatusUnauthorized)

		return
	}

	var question map[string]string

	err := json.NewDecoder(request.Body).Decode(&question)
	if err != nil || request.URL.Path != "/v1/ccp/signedContractData" ||
		question["certificateInstallationReq"] != exiRequest ||
		question["xsdMsgDefNamespace"] != namespace {
		writer.WriteHeader(http.StatusBadRequest)

		return
	}

	if s.status != 0 {
		writer.WriteHeader(s.status)
	}

	_, _ = fmt.Fprint(writer, s.answer)
}

// contractsOf returns the answer of a provider with these messages.
func contractsOf(contracts ...string) string {
	entries := make([]string, len(contracts))
	for index, message := range contracts {
		entries[index] = `{"messageDef": {"certificateInstallationRes": "` +
			encoded(message) + `"}}`
	}

	return `{"CCPResponse": {"emaidContent": [` +
		strings.Join(entries, ",") + `]}}`
}

func encoded(message string) string {
	return base64.StdEncoding.EncodeToString([]byte(message))
}

func evRequest(chains *int32) *messages.Get15118EVCertificateRequest {
	return &messages.Get15118EVCertificateRequest{
		Iso15118SchemaVersion:            namespace,
		ExiRequest:                       exiRequest,
		MaximumContractCertificateChains: chains,
	}
}

func newProvider(
	t *testing.T, played *contractServer,
) *contract.Provider {
	t.Helper()

	server := httptest.NewServer(played)
	t.Cleanup(server.Close)

	return contract.NewProvider(server.URL + "/")
}

// The number of contracts goes down by one with each request (M01.FR.07). A
// request of ISO 15118-2 has no such number (M01.FR.02).
func TestProviderNext(t *testing.T) {
	t.Parallel()

	played := new(contractServer)
	played.answer = contractsOf(firstEXI, "two", "three")
	provider := newProvider(t, played)

	exi, remaining, err := provider.Next(t.Context(), station, evRequest(nil))
	if exi != encoded(firstEXI) || remaining != nil || err != nil {
		t.Errorf("Next = %q, %v, %v; want the first without a number",
			exi, remaining, err)
	}

	chains := int32(10)

	for index, want := range []string{firstEXI, "two", "three", firstEXI} {
		exi, remaining, err = provider.Next(
			t.Context(), []string{station, "cs001"}[index%2],
			evRequest(&chains),
		)
		if err != nil || exi != encoded(want) || remaining == nil ||
			*remaining != int32(2-index%3) {
			t.Errorf("Next = %q, %v, %v; want %q", exi, remaining, err, want)
		}
	}

	if got := played.tokens.Load(); got != 1 {
		t.Errorf("tokens = %d; want one for all requests", got)
	}
}

// When the provider does not take the token any more, the next request gets a
// new one.
func TestProviderNewToken(t *testing.T) {
	t.Parallel()

	played := new(contractServer)
	played.answer = contractsOf(firstEXI)
	provider := newProvider(t, played)

	for range 2 {
		_, _, err := provider.Next(t.Context(), station, evRequest(nil))
		if err != nil {
			t.Error(err)
		}

		played.tokens.Add(1)
	}
}

func TestProviderErrors(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		answer string
		status int
	}{
		"no contracts": {contractsOf(), 0},
		"no JSON":      {"text", 0},
		"refused":      {"", http.StatusBadRequest},
		"no token":     {"", http.StatusUnauthorized},
	} {
		played := new(contractServer)
		played.answer, played.status = test.answer, test.status

		exi, _, err := newProvider(t, played).
			Next(t.Context(), station, evRequest(nil))
		if !errors.Is(err, contract.ErrProvider) || exi != "" {
			t.Errorf("%s: %q, %v; want ErrProvider", name, exi, err)
		}
	}

	for _, address := range []string{"http://127.0.0.1:1", ":"} {
		_, _, err := contract.NewProvider(address).
			Next(t.Context(), station, evRequest(nil))
		if !errors.Is(err, contract.ErrProvider) {
			t.Errorf("%s: %v; want ErrProvider", address, err)
		}
	}
}
