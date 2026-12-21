//go:build !unit && !integration

package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
)

// listen returns a listener on a free loopback port.
func listen(t *testing.T) net.Listener {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(
		t.Context(), "tcp", "127.0.0.1:0",
	)
	if err != nil {
		t.Fatal(err)
	}

	return listener
}

// serve answers requests until its context ends, then stops cleanly.
func TestServeStopsOnCancel(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())

	var logs bytes.Buffer

	logger := slog.New(slog.NewTextHandler(&logs, nil))
	listener := listen(t)
	reached := make(chan struct{})
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(reached)
		cancel()
	})
	done := make(chan error, oneError)

	go func() { done <- serve(ctx, logger, listener, handler) }()

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()

	<-reached

	err = <-done
	if err != nil {
		t.Fatalf("serve error = %v", err)
	}

	wants := []string{
		"reference CSMS started", "api=127.0.0.1:", "reference CSMS stopped",
	}

	for _, want := range wants {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs = %q, want %q", logs.String(), want)
		}
	}
}

// serve returns the error of a listener it cannot accept on.
func TestServeClosedListener(t *testing.T) {
	t.Parallel()

	listener := listen(t)
	_ = listener.Close()

	logger := slog.New(slog.DiscardHandler)

	err := serve(t.Context(), logger, listener, http.NotFoundHandler())
	if err == nil {
		t.Fatal("serve on a closed listener: error = nil")
	}
}
