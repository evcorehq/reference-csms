// Package pgtest gives tests a PostgreSQL database of their own.
//
// The tests that need PostgreSQL carry the postgres build tag. make
// test-postgres runs them against the server at OCPP_DATABASE_URL; without
// OCPP_DATABASE_URL they are skipped. Each test gets a new database,
// dropped when the test ends, so tests can run in parallel on one server.
package pgtest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	// Registers the "pgx" database/sql driver.
	_ "github.com/jackc/pgx/v5/stdlib"
)

// EnvURL is the environment variable that holds the test server URL.
const EnvURL = "OCPP_DATABASE_URL"

// URL returns the URL of a new, empty database for t, on the server of
// [EnvURL]. It skips t when [EnvURL] is not set.
func URL(t *testing.T) string {
	t.Helper()

	base := os.Getenv(EnvURL)
	if base == "" {
		t.Skip(EnvURL + " is not set")
	}

	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatalf("open %s: %v", EnvURL, err)
	}

	t.Cleanup(func() { _ = admin.Close() })

	name := "test_" + strings.ToLower(rand.Text())

	_, err = admin.ExecContext(t.Context(), "CREATE DATABASE "+name)
	if err != nil {
		t.Fatalf("create database: %v", err)
	}

	t.Cleanup(func() {
		_, _ = admin.ExecContext(
			context.Background(), "DROP DATABASE "+name+" WITH (FORCE)",
		)
	})

	dbURL, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse %s: %v", EnvURL, err)
	}

	dbURL.Path = "/" + name

	return dbURL.String()
}

// Open returns a connection to a new, empty database for t, closed when t
// ends. It skips t when [EnvURL] is not set.
func Open(t *testing.T) *sql.DB {
	t.Helper()

	conn, err := sql.Open("pgx", URL(t))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}
