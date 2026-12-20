// Command reference-csms runs the reference CSMS: a small CSMS on top of
// the evcore OCPP engine.
//
// It reads its settings from the environment, with the names of the
// engine's settings table:
//
//	OCPP_DATABASE_URL  Required. The PostgreSQL 19 database, as a URL:
//	                   postgres://user:password@host:5432/name. The
//	                   reference CSMS keeps its tables in the schema
//	                   reference_csms, so it can share a database with the
//	                   engine.
//	OCPP_LOG_LEVEL     Optional. debug, info (the default), warn or error.
//
// At start it runs the migrations, then opens the token table. It stops
// on SIGINT or SIGTERM.
//
// The Decider service is not served yet. It comes with the Decider API of
// github.com/evcorehq/ocppapi.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/postgres"
)

// exitFailure is the exit code when the program cannot start.
const exitFailure = 1

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM,
	)

	err := run(ctx, os.Getenv, os.Stderr)

	stop()

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "reference-csms:", err)

		os.Exit(exitFailure)
	}
}

// run starts the reference CSMS and returns when ctx ends or when start
// fails.
func run(
	ctx context.Context,
	getenv func(string) string,
	logOut io.Writer,
) error {
	settings, err := readSettings(getenv)
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(
		logOut,
		&slog.HandlerOptions{
			AddSource:   false,
			Level:       settings.LogLevel,
			ReplaceAttr: nil,
		},
	))

	conn, err := sql.Open("pgx", settings.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}

	defer func() { _ = conn.Close() }()

	err = postgres.Migrate(ctx, conn)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	// The Decider is built now, so the wiring is checked at start. The
	// Decider service will serve it once ocppapi has the Decider API.
	_ = decider.New(postgres.NewTokenStore(conn))

	logger.InfoContext(ctx, "reference CSMS started")
	<-ctx.Done()
	logger.InfoContext(context.WithoutCancel(ctx), "reference CSMS stopped")

	return nil
}
