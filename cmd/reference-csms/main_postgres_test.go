//go:build postgres

package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/reference-csms/internal/testutil/pgtest"
)

func TestRun(t *testing.T) {
	t.Parallel()

	getenv := env(map[string]string{envDatabaseURL: pgtest.URL(t)})

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	var logs bytes.Buffer

	err := run(ctx, getenv, &logs)
	if err != nil {
		t.Fatalf("run error = %v", err)
	}

	for _, want := range []string{
		"reference CSMS started",
		"reference CSMS stopped",
	} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs = %q, want %q", logs.String(), want)
		}
	}
}
