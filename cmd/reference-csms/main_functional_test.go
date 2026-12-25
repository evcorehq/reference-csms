//go:build !unit && !integration

package main

import (
	"bytes"
	"log/slog"
	"testing"
)

// lookup returns a getenv function over values, in place of os.Getenv.
func lookup(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestRunNoDatabase(t *testing.T) {
	t.Parallel()

	// Port 1 on the loopback address refuses the connection at once.
	getenv := lookup(map[string]string{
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

// Without a Certificate Authority there is no signer. A file that does not
// exist stops the start.
func TestStartSigner(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)

	//nolint:exhaustruct_v5 // startSigner reads the two files only
	signer, stop, err := startSigner(t.Context(), logger, settings{}, nil)
	if signer != nil || err != nil {
		t.Errorf("no files: signer %v, error %v; want neither", signer, err)
	}

	stop()

	//nolint:exhaustruct_v5 // see above
	_, _, err = startSigner(t.Context(), logger, settings{
		StationCACertFile: "missing.pem", StationCAKeyFile: "missing.key",
	}, nil)
	if err == nil {
		t.Error("missing files: error = nil")
	}
}
