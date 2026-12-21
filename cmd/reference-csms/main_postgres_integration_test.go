//go:build !unit && !functional

package main

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/reference-csms/internal/testutil/pgtest"
	"github.com/evcorehq/testkit/testdb"
)

// startTimeout bounds the wait for the program to start.
const startTimeout = 30 * time.Second

// oneResult is the buffer of a channel that carries one result.
const oneResult = 1

const (
	started = "reference CSMS started"
	stopped = "reference CSMS stopped"
)

// getenvOf returns a getenv function over values, in place of os.Getenv.
func getenvOf(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

// startWriter keeps the program's logs and closes ready at the first write
// that holds started.
type startWriter struct {
	ready chan struct{}
	logs  bytes.Buffer
	mu    sync.Mutex
	once  sync.Once
}

func (w *startWriter) Write(line []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if bytes.Contains(line, []byte(started)) {
		w.once.Do(func() { close(w.ready) })
	}

	return w.logs.Write(line) //nolint:wrapcheck // bytes.Buffer never fails
}

func (w *startWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.logs.String()
}

// The program migrates a real PostgreSQL 19 database, starts, and stops
// when its context ends.
func TestRun(t *testing.T) {
	t.Parallel()

	getenv := getenvOf(map[string]string{
		envDatabaseURL: pgtest.URL(t, testdb.Pool(t)),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	logs := &startWriter{
		ready: make(chan struct{}),
		logs:  bytes.Buffer{},
		mu:    sync.Mutex{},
		once:  sync.Once{},
	}
	done := make(chan error, oneResult)

	go func() { done <- run(ctx, getenv, logs) }()

	select {
	case <-logs.ready:
	case err := <-done:
		t.Fatalf("run ended before the start: %v", err)
	case <-time.After(startTimeout):
		t.Fatalf("not started after %v; logs %q", startTimeout, logs)
	}

	cancel()

	err := <-done
	if err != nil {
		t.Fatalf("run error = %v", err)
	}

	if !strings.Contains(logs.String(), stopped) {
		t.Errorf("logs = %q, want %q", logs.String(), stopped)
	}
}
