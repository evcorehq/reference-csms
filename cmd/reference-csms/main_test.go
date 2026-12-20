package main

import (
	"bytes"
	"io"
	"testing"
)

func TestRunBadSettings(t *testing.T) {
	t.Parallel()

	err := run(t.Context(), env(nil), io.Discard)
	if err == nil {
		t.Fatal("run with no settings: error = nil")
	}
}

func TestRunNoDatabase(t *testing.T) {
	t.Parallel()

	// Port 1 on the loopback address refuses the connection at once.
	getenv := env(map[string]string{
		envDatabaseURL: "postgres://csms@127.0.0.1:1/csms?connect_timeout=2",
	})

	var logs bytes.Buffer

	err := run(t.Context(), getenv, &logs)
	if err == nil {
		t.Fatal("run with no database: error = nil")
	}

	if logs.String() != "" {
		t.Errorf("run logged %q before it started", logs.String())
	}
}
