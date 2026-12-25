//go:build !unit && !integration

package main

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"

	"github.com/evcorehq/reference-csms/cost"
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
func TestStartSigners(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)

	//nolint:exhaustruct_v5 // startSigners reads the two files only
	none, stop, err := startSigners(t.Context(), logger, settings{}, nil)
	if none.ocpp16 != nil || none.ocpp201 != nil ||
		none.ocpp21 != nil || err != nil {
		t.Errorf("no files: signers %v, error %v; want neither", none, err)
	}

	stop()

	//nolint:exhaustruct_v5 // see above
	_, _, err = startSigners(t.Context(), logger, settings{
		StationCACertFile: "missing.pem", StationCAKeyFile: "missing.key",
	}, nil)
	if err == nil {
		t.Error("missing files: error = nil")
	}
}

// Without a price no cost is known. A price that is no number stops the start.
func TestNewCosts(t *testing.T) {
	t.Parallel()

	costs, err := newCosts("", nil)
	if costs.ocpp201 != nil || costs.ocpp21 != nil || err != nil {
		t.Errorf("no price: costs %v, error %v; want neither", costs, err)
	}

	costs, err = newCosts("0.25", nil)
	if costs.ocpp201 == nil || costs.ocpp21 == nil || err != nil {
		t.Errorf("a price: costs %v, error %v; want costs", costs, err)
	}

	_, err = newCosts("cheap", nil)
	if !errors.Is(err, cost.ErrInvalidPrice) {
		t.Errorf("error = %v, want %v", err, cost.ErrInvalidPrice)
	}
}
