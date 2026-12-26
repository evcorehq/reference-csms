package contract

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/ocppapi/ocpp21/messages"
)

const (
	// providerTimeout is the time that the provider has for one request.
	providerTimeout = 10 * time.Second
	// maxAnswerBytes is the largest answer of the provider that is read. Three
	// messages for an EV need about 10 KiB.
	maxAnswerBytes = 1 << 20

	// next is the one contract that an answer gives.
	next = 1

	pathToken     = "/token"
	pathContracts = "/v1/ccp/signedContractData"
)

// ErrProvider means that the contract certificate provider gave no contract.
var ErrProvider = errors.New("contract: no contract from the provider")

// errToken: the provider did not take the token.
var errToken = errors.New("contract: the token is not valid")

// Provider gets contract certificates from a contract certificate provider with
// the HTTP API of the Hubject Plug&Charge ecosystem. Build it with
// [NewProvider]. It is safe for concurrent use.
type Provider struct {
	client *http.Client
	given  map[string]int
	base   string
	token  string
	guard  sync.Mutex
}

// NewProvider returns a Provider. base is the address of the HTTP API, such as
// http://localhost:8110. Its path /token gives the token for the other
// requests.
func NewProvider(base string) *Provider {
	return &Provider{
		//nolint:exhaustruct_v5 // the zero values are the defaults of http
		client: &http.Client{Timeout: providerTimeout},
		given:  map[string]int{},
		base:   strings.TrimRight(base, "/"),
		token:  "",
		guard:  sync.Mutex{},
	}
}

// Next passes the request of an EV on the station to the provider. It returns
// the exiResponse in base64, and how many contracts remain. The number is nil
// when the request does not say how many chains the EV takes: only ISO 15118-20
// has more than one (M01.FR.04 and M01.FR.07). Then each request gets the next
// contract, and after the last one the first one again. The error wraps
// [ErrProvider].
func (p *Provider) Next(
	ctx context.Context,
	stationID string,
	request *messages.Get15118EVCertificateRequest,
) (string, *int32, error) {
	// One request at a time, so that each contract goes out once.
	p.guard.Lock()
	defer p.guard.Unlock()

	responses, err := p.contracts(ctx, request)
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", ErrProvider, err)
	}

	if len(responses) == none {
		return "", nil, fmt.Errorf("%w: an empty answer", ErrProvider)
	}

	if request.MaximumContractCertificateChains == nil {
		return encode(responses[first]), nil, nil
	}

	key := strings.ToLower(stationID)
	place := p.given[key] % len(responses)
	p.given[key] += next

	//nolint:gosec // the answer has at most 1 MiB
	left := int32(len(responses) - place - next)

	return encode(responses[place]), &left, nil
}

func encode(message []byte) string {
	return base64.StdEncoding.EncodeToString(message)
}

// contracts returns the responses for the EV, one for each contract. When the
// provider does not take the token any more, it gets a new one.
func (p *Provider) contracts(
	ctx context.Context,
	request *messages.Get15118EVCertificateRequest,
) ([][]byte, error) {
	if p.token != "" {
		responses, err := p.ask(ctx, request)
		if !errors.Is(err, errToken) {
			return responses, err
		}
	}

	err := p.logIn(ctx)
	if err != nil {
		return nil, err
	}

	return p.ask(ctx, request)
}

// logIn gets a token with the client credentials grant (RFC 6749, section
// 4.4).
func (p *Provider) logIn(ctx context.Context) error {
	form := url.Values{"grant_type": {"client_credentials"}}

	var answer struct {
		//nolint:tagliatelle // the name of OAuth 2.0
		Token string `json:"access_token"`
	}

	err := p.post(ctx, pathToken, "application/x-www-form-urlencoded",
		[]byte(form.Encode()), &answer)
	if err != nil {
		return err
	}

	p.token = answer.Token

	return nil
}

// contractData is the answer of the provider to the request of an EV.
type contractData struct {
	Response contractResponse `json:"CCPResponse"` //nolint:tagliatelle // API
}

type contractResponse struct {
	Contents []contractContent `json:"emaidContent"`
}

type contractContent struct {
	Message contractMessage `json:"messageDef"`
}

type contractMessage struct {
	EXI []byte `json:"certificateInstallationRes"`
}

// ask sends the request of an EV to the provider.
func (p *Provider) ask(
	ctx context.Context,
	request *messages.Get15118EVCertificateRequest,
) ([][]byte, error) {
	body, err := json.Marshal(map[string]string{
		"certificateInstallationReq": request.GetExiRequest(),
		"xsdMsgDefNamespace":         request.GetIso15118SchemaVersion(),
	})
	if err != nil {
		return nil, fmt.Errorf("write the request: %w", err)
	}

	var answer contractData

	err = p.post(ctx, pathContracts, "application/json", body, &answer)
	if err != nil {
		return nil, err
	}

	responses := make([][]byte, len(answer.Response.Contents))
	for index, content := range answer.Response.Contents {
		responses[index] = content.Message.EXI
	}

	return responses, nil
}

// post sends a request to the provider and reads the JSON answer.
func (p *Provider) post(
	ctx context.Context, path, kind string, body []byte, answer any,
) error {
	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, p.base+path, bytes.NewReader(body),
	)
	if err != nil {
		return fmt.Errorf("write the request: %w", err)
	}

	request.Header.Set("Content-Type", kind)
	request.Header.Set("Authorization", "Bearer "+p.token)

	response, err := p.client.Do(request)
	if err != nil {
		return fmt.Errorf("send the request: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return errToken
	default:
		//nolint:err113 // the status is all there is to say
		return fmt.Errorf("%s: HTTP status %d", path, response.StatusCode)
	}

	err = json.NewDecoder(io.LimitReader(response.Body, maxAnswerBytes)).
		Decode(answer)
	if err != nil {
		return fmt.Errorf("read the answer: %w", err)
	}

	return nil
}
