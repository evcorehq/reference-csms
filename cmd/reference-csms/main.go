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
//	OCPP_OPERATOR_API_LISTEN_ADDRESS
//	                   Optional. Where the HTTP API listens, as host:port:
//	                   the token API and the operator commands. The default
//	                   is :8081.
//	OCPP_ENGINE_API_ADDRESS
//	                   Optional. The engine's API, as host:port, where the
//	                   operator commands go (gRPC). The default is
//	                   localhost:8080, the engine's own default.
//	OCPP_ENGINE_API_TOKEN
//	                   Required. The token of the engine's API: its
//	                   OCPP_API_TOKEN.
//	OCPP_ENGINE_API_CA_FILE
//	                   Optional. A PEM file with the CAs that signed the
//	                   certificate of the engine's API. It turns on TLS.
//	OCPP_DECIDER_LISTEN_ADDRESS
//	                   Optional. Where the Decider service listens, as
//	                   host:port. The default is :8082. Point the engine's
//	                   OCPP_DECIDER_ADDRESS at it.
//	OCPP_LOG_LEVEL     Optional. debug, info (the default), warn or error.
//
// At start it runs the migrations, opens the token table, and serves two
// things: an HTTP API with the token API of package
// github.com/evcorehq/reference-csms/tokenapi and the operator commands of
// package github.com/evcorehq/reference-csms/commandapi, and the OCPP 1.6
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
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/evcorehq/ocppapi/ocpp16/command"
	"github.com/evcorehq/reference-csms/commandapi"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/engineapi"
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

	engine, err := engineapi.Dial(settings.EngineAPI)
	if err != nil {
		return err //nolint:wrapcheck // the error names the setting
	}

	defer func() { _ = engine.Close() }()

	services, err := listen(
		ctx, settings, tokens, command.NewCommandServiceClient(engine),
	)
	if err != nil {
		return err
	}

	return serve(ctx, logger, services...)
}

// listen opens the listeners of the HTTP API (tokens and operator
// commands) and of the Decider service, on the token table tokens and the
// engine's Command API. On a failure it closes what it opened.
func listen(
	ctx context.Context,
	settings settings,
	tokens token.Store,
	engine command.CommandServiceClient,
) ([]service, error) {
	config := new(net.ListenConfig)

	apiListener, err := config.Listen(
		ctx, "tcp", settings.OperatorAPIListenAddress,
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
		httpService(ctx, "api", apiListener, apiHandler(tokens, engine)),
		deciderService(deciderListener, decider.New(tokens)),
	}, nil
}

// apiHandler returns the HTTP API: the token API under /tokens and the
// operator commands under /stations. Any other path goes to the token API,
// which answers 404 in JSON.
func apiHandler(
	tokens token.Store,
	engine command.CommandServiceClient,
) http.Handler {
	tokenHandler := tokenapi.NewHandler(tokens)

	mux := http.NewServeMux()
	mux.Handle("/", tokenHandler)
	mux.Handle("/stations/", commandapi.NewHandler(engine))

	return mux
}
