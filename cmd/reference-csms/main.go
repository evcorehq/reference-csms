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
//	OCPP_DECIDER_LISTEN_ADDRESS
//	                   Optional. Where the Decider service listens, as
//	                   host:port. The default is :8082. Point the engine's
//	                   OCPP_DECIDER_ADDRESS at it.
//	OCPP_LOG_LEVEL     Optional. debug, info (the default), warn or error.
//
// At start it runs the migrations, opens the token table, and serves two
// things on it: the token API of package
// github.com/evcorehq/reference-csms/tokenapi over HTTP, and the OCPP 1.6
// Decider service of package
// github.com/evcorehq/reference-csms/decider/ocpp16 over gRPC, with no
// TLS. It stops on SIGINT or SIGTERM: it stops taking requests and gives
// the ones in progress up to 10 seconds to finish.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/postgres"
	"github.com/evcorehq/reference-csms/token"
	"github.com/evcorehq/reference-csms/tokenapi"
)

// exitFailure is the exit code when the program cannot start.
const exitFailure = 1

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

	services, err := listen(ctx, settings, tokens)
	if err != nil {
		return err
	}

	return serve(ctx, logger, services...)
}

// listen opens the listeners of the token API and the Decider service, on
// the token table tokens. On a failure it closes what it opened.
func listen(
	ctx context.Context,
	settings settings,
	tokens token.Store,
) ([]service, error) {
	config := new(net.ListenConfig)

	apiListener, err := config.Listen(
		ctx, "tcp", settings.TokenAPIListenAddress,
	)
	if err != nil {
		return nil, fmt.Errorf("token API: %w", err)
	}

	deciderListener, err := config.Listen(
		ctx, "tcp", settings.DeciderListenAddress,
	)
	if err != nil {
		_ = apiListener.Close()

		return nil, fmt.Errorf("decider: %w", err)
	}

	return []service{
		httpService(ctx, "api", apiListener, tokenapi.NewHandler(tokens)),
		deciderService(deciderListener, decider.New(tokens)),
	}, nil
}
