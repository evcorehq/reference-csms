package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// operatorTimeout is longer than the engine waits for a Charge Point.
	operatorTimeout = 2 * time.Minute
	// maxAnswer bounds an answer; GetConfiguration.conf is the longest.
	maxAnswer = 1 << 20
)

// Operator is a client of the HTTP API of the reference CSMS. Build it with
// [NewOperator].
type Operator struct {
	address string
	client  *http.Client
}

// NewOperator returns a client of the API at address, as host:port.
func NewOperator(address string) *Operator {
	client := new(http.Client)
	client.Timeout = operatorTimeout

	return &Operator{address: address, client: client}
}

// apiError is the body of an answer that is not 2xx.
type apiError struct {
	Error string `json:"error"`
}

// do sends a request and returns the body of the answer. A refused request
// is an error with the reason of the API.
func (o *Operator) do(method, path, body string) (string, error) {
	request, err := http.NewRequestWithContext(
		context.Background(), method, "http://"+o.address+path,
		strings.NewReader(body),
	)
	if err != nil {
		return "", fmt.Errorf("request: %w", err)
	}

	response, err := o.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("reference CSMS: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	answer, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return "", fmt.Errorf("answer: %w", err)
	}

	if response.StatusCode >= http.StatusMultipleChoices {
		var refused apiError

		_ = json.Unmarshal(answer, &refused)

		//nolint:err113 // the text is for the user, no code checks it
		return "", fmt.Errorf("%s: %s", response.Status, refused.Error)
	}

	return string(bytes.TrimSpace(answer)), nil
}

// command sends body, the .req payload of action, to a Charge Point and
// returns the .conf payload.
func (o *Operator) command(station, action, body string) (string, error) {
	return o.do(
		http.MethodPost,
		"/stations/"+url.PathEscape(station)+"/commands/"+action,
		body,
	)
}
