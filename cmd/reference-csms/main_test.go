//go:build !functional && !integration

package main

import (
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
