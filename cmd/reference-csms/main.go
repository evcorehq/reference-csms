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
//	OCPP_TOKEN_API_LISTEN_ADDRESS
//	                   Optional. Where the token API listens, as host:port.
//	                   The default is :8081.
//	OCPP_LOG_LEVEL     Optional. debug, info (the default), warn or error.
//
// At start it runs the migrations, opens the token table and serves the
// token API of package github.com/evcorehq/reference-csms/tokenapi over
// HTTP. It stops on SIGINT or SIGTERM: it stops taking requests and gives
// the ones in progress up to 10 seconds to finish.
//
// The Decider service is not served yet. It comes with the Decider API of
// github.com/evcorehq/ocppapi.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/postgres"
	"github.com/evcorehq/reference-csms/tokenapi"
)

// exitFailure is the exit code when the program cannot start.
const exitFailure = 1

// oneError is the buffer of a channel that carries one error.
const oneError = 1

// The timeouts of the token API server.
const (
	// readHeaderTimeout bounds the time a client takes to send the
	// request header, so a slow client cannot hold a connection open.
	readHeaderTimeout = 10 * time.Second
	// shutdownTimeout bounds the time the requests in progress get to
	// finish when the program stops.
	shutdownTimeout = 10 * time.Second
)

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

	tokens := postgres.NewTokenStore(conn)

	// The Decider is built now, so the wiring is checked at start. The
	// Decider service will serve it once ocppapi has the Decider API.
	_ = decider.New(tokens)

	listener, err := new(net.ListenConfig).Listen(
		ctx, "tcp", settings.TokenAPIListenAddress,
	)
	if err != nil {
		return fmt.Errorf("token API: %w", err)
	}

	return serve(ctx, logger, listener, tokenapi.NewHandler(tokens))
}

// serve serves handler on listener until ctx ends, then shuts the server
// down. It logs when it starts and when it stops.
func serve(
	ctx context.Context,
	logger *slog.Logger,
	listener net.Listener,
	handler http.Handler,
) error {
	//nolint:exhaustruct_v5 // the zero values of the other fields are right
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	failed := make(chan error, oneError)

	go func() { failed <- server.Serve(listener) }()

	logger.InfoContext(
		ctx, "reference CSMS started",
		slog.String("api", listener.Addr().String()),
	)

	select {
	case err := <-failed:
		return fmt.Errorf("token API: %w", err)
	case <-ctx.Done():
	}

	stopCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx), shutdownTimeout,
	)
	defer cancel()

	err := server.Shutdown(stopCtx)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("token API: shut down: %w", err)
	}

	logger.InfoContext(stopCtx, "reference CSMS stopped")

	return nil
}
