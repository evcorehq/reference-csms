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
//	                   the token API, the boot answers and the operator
//	                   commands. The default is :8081.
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
//	                   Optional. Where the Decider services listen, as
//	                   host:port. The default is :8082. Point the engine's
//	                   OCPP_DECIDER_ADDRESS at it.
//	OCPP_STATION_CA_CERT_FILE, OCPP_STATION_CA_KEY_FILE
//	                   Optional, both or neither. PEM files with the
//	                   certificate and the private key of a test Certificate
//	                   Authority, which signs the new certificates of the
//	                   Charge Points. Without them every
//	                   SignCertificate.req is Rejected.
//	OCPP_LOG_LEVEL     Optional. debug, info (the default), warn or error.
//
// At start it runs the migrations, opens its tables, and serves two things:
//
//   - An HTTP API with the token API of package
//     github.com/evcorehq/reference-csms/tokenapi, the boot answers of
//     package github.com/evcorehq/reference-csms/bootapi and the operator
//     commands of package github.com/evcorehq/reference-csms/commandapi.
//   - The Decider services of OCPP 1.6, 2.0.1 and 2.1, of the packages
//     github.com/evcorehq/reference-csms/decider/ocpp16,
//     github.com/evcorehq/reference-csms/decider/ocpp201 and
//     github.com/evcorehq/reference-csms/decider/ocpp21, over gRPC, with no
//     TLS.
//
// It stops on SIGINT or SIGTERM: it stops taking requests and gives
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
	"sync"
	"syscall"
	"time"

	"github.com/evcorehq/ocppapi/admin"
	command16 "github.com/evcorehq/ocppapi/ocpp16/command"
	command201 "github.com/evcorehq/ocppapi/ocpp201/command"
	data201 "github.com/evcorehq/ocppapi/ocpp201/data"
	command21 "github.com/evcorehq/ocppapi/ocpp21/command"
	data21 "github.com/evcorehq/ocppapi/ocpp21/data"
	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/bootapi"
	"github.com/evcorehq/reference-csms/commandapi"
	"github.com/evcorehq/reference-csms/cost"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/decider/ocpp16"
	"github.com/evcorehq/reference-csms/decider/ocpp201"
	"github.com/evcorehq/reference-csms/decider/ocpp21"
	"github.com/evcorehq/reference-csms/engineapi"
	"github.com/evcorehq/reference-csms/postgres"
	"github.com/evcorehq/reference-csms/renewal"
	"github.com/evcorehq/reference-csms/token"
	"github.com/evcorehq/reference-csms/tokenapi"
	"google.golang.org/grpc"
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

	engine, err := engineapi.Dial(settings.EngineAPI)
	if err != nil {
		return err //nolint:wrapcheck // the error names the setting
	}

	defer func() { _ = engine.Close() }()

	return runWith(ctx, logger, settings, conn, engine)
}

// runWith serves on a migrated database and a connection to the engine, until
// ctx ends.
func runWith(
	ctx context.Context,
	logger *slog.Logger,
	settings settings,
	conn *sql.DB,
	engine grpc.ClientConnInterface,
) error {
	costs, err := newCosts(settings.PricePerKWh, engine)
	if err != nil {
		return err
	}

	signers, stopSigners, err := startSigners(ctx, logger, settings, engine)
	if err != nil {
		return err
	}
	defer stopSigners()

	tokens := postgres.NewTokenStore(conn)
	boots := postgres.NewBootStore(conn)
	answers := decider.New(tokens, boots)

	services, err := listen(
		ctx, settings,
		apiHandler(tokens, boots, engine),
		deciders{
			ocpp16:  ocpp16.NewServer(answers, signers.ocpp16),
			ocpp201: ocpp201.NewServer(answers, costs.ocpp201, signers.ocpp201),
			ocpp21:  ocpp21.NewServer(answers, costs.ocpp21, signers.ocpp21),
		},
	)
	if err != nil {
		return err
	}

	return serve(ctx, logger, services...)
}

// costs holds what gives the total cost of the transactions of each OCPP
// version that has one. Both are nil when there is no price.
type costs struct {
	ocpp201 ocpp201.Costs
	ocpp21  ocpp21.Costs
}

// newCosts returns the costs with the price of the settings.
func newCosts(
	pricePerKWh string,
	engine grpc.ClientConnInterface,
) (costs, error) {
	if pricePerKWh == "" {
		return costs{ocpp201: nil, ocpp21: nil}, nil
	}

	tariff, err := cost.NewTariff(pricePerKWh)
	if err != nil {
		return costs{}, fmt.Errorf("%s: %w", envPricePerKWh, err)
	}

	return costs{
		ocpp201: cost.NewCalculator201(
			tariff, data201.NewDataServiceClient(engine),
		),
		ocpp21: cost.NewCalculator21(
			tariff, data21.NewDataServiceClient(engine),
		),
	}, nil
}

// signers holds what gets the Certificate Signing Requests of each OCPP version
// signed. All are nil when there is no Certificate Authority.
type signers struct {
	ocpp16  ocpp16.Signer
	ocpp201 ocpp201.Signer
	ocpp21  ocpp21.Signer
}

// startSigners starts the renewal of the certificates of the stations, and
// returns the function that stops it. Without a Certificate Authority in the
// settings there is no signer.
func startSigners(
	ctx context.Context,
	logger *slog.Logger,
	settings settings,
	engine grpc.ClientConnInterface,
) (signers, func(), error) {
	if settings.StationCACertFile == "" {
		return signers{ocpp16: nil, ocpp201: nil, ocpp21: nil}, func() {}, nil
	}

	authority, err := renewal.LoadAuthority(
		settings.StationCACertFile, settings.StationCAKeyFile,
	)
	if err != nil {
		//nolint:wrapcheck // the error names the file
		return signers{ocpp16: nil, ocpp201: nil, ocpp21: nil}, nil, err
	}

	stations := admin.NewAdministrationServiceClient(engine)
	renewer16 := renewal.New(authority, stations,
		renewal.OCPP16(command16.NewCommandServiceClient(engine)))
	renewer201 := renewal.New(authority, stations,
		renewal.OCPP201(command201.NewCommandServiceClient(engine)))
	renewer21 := renewal.New(authority, stations,
		renewal.OCPP21(command21.NewCommandServiceClient(engine)))

	ctx, cancel := context.WithCancel(ctx)

	var running sync.WaitGroup

	for _, renewer := range []*renewal.Renewer{
		renewer16, renewer201, renewer21,
	} {
		running.Go(func() {
			renewer.Run(ctx, func(stationID string, err error) {
				reportRenewal(ctx, logger, stationID, err)
			})
		})
	}

	return signers{
		ocpp16: renewer16, ocpp201: renewer201, ocpp21: renewer21,
	}, func() {
		cancel()
		running.Wait()
	}, nil
}

// reportRenewal logs the end of a renewal.
func reportRenewal(
	ctx context.Context,
	logger *slog.Logger,
	stationID string,
	err error,
) {
	station := slog.String("station", stationID)

	if err != nil {
		logger.WarnContext(ctx, "certificate not renewed", station,
			slog.Any("error", err))

		return
	}

	logger.InfoContext(ctx, "certificate renewed", station)
}

// listen opens the listeners of the HTTP API, which api serves, and of the
// Decider services, which answers serves. On a failure it closes what it
// opened.
func listen(
	ctx context.Context,
	settings settings,
	api http.Handler,
	answers deciders,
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
		httpService(ctx, "api", apiListener, api),
		deciderService(deciderListener, answers),
	}, nil
}

// apiHandler returns the HTTP API: the token API under /tokens, and the boot
// answers and the operator commands under /stations. Any other path goes to the
// token API, which answers 404 in JSON.
func apiHandler(
	tokens token.Store,
	boots boot.Store,
	engine grpc.ClientConnInterface,
) http.Handler {
	tokenHandler := tokenapi.NewHandler(tokens)

	mux := http.NewServeMux()
	mux.Handle("/", tokenHandler)
	mux.Handle(bootapi.Path, bootapi.NewHandler(boots))
	mux.Handle("/stations/", commandapi.NewHandler(engine))

	return mux
}
