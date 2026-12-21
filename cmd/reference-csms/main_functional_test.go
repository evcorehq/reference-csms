//go:build !unit && !integration

package main

import (
	"bytes"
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
