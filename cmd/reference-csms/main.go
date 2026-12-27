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
//	OCPP_PRICE_PER_KWH Optional. The price of one kWh with taxes, such as
//	                   0.25, for the total cost in OCPP 2.0.1 and 2.1.
//	OCPP_V2G_CA_CERT_FILE, OCPP_V2G_CA_KEY_FILE
//	                   Optional, both or neither. PEM files with the
//	                   certificate and the private key of a test V2G root or
//	                   sub CA (ISO 15118). It signs the V2G certificates of
//	                   the stations of OCPP 2.0.1 and 2.1, and the contract
//	                   certificates of the EVs must be below it. Without them
//	                   each one of the two is refused.
//	OCPP_CONTRACT_PROVIDER_URL
//	                   Optional. The address of a contract certificate
//	                   provider with the HTTP API of the Hubject Plug&Charge
//	                   ecosystem. The requests of an EV for a contract
//	                   certificate go there (OCPP 2.0.1 and 2.1, M01 and M02).
//	                   Without it each one gets Failed.
//	OCPP_PUBLIC_URL    Optional. The address where a driver reaches the HTTP
//	                   API, such as https://csms.example.com. It starts the
//	                   address of a receipt in OCPP 2.1. Without it a
//	                   station gets no address.
//	OCPP_WEB_PAYMENT_SECRET
//	                   Optional. The shared secret of the QR codes of the
//	                   stations of OCPP 2.1 (WebPaymentsCtrlr.SharedSecret).
//	                   Without it no QR code is valid.
//	OCPP_LOG_LEVEL     Optional. debug, info (the default), warn or error.
//
// At start it runs the migrations, opens its tables, and serves two things:
//
//   - An HTTP API with the token API of package
//     github.com/evcorehq/reference-csms/tokenapi, the boot answers of
//     package github.com/evcorehq/reference-csms/bootapi, the operator
//     commands of package github.com/evcorehq/reference-csms/commandapi, the
//     transaction limits of package
//     github.com/evcorehq/reference-csms/chargingapi and the payments of
//     package github.com/evcorehq/reference-csms/paymentapi.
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
	"crypto/x509"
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
	"github.com/evcorehq/reference-csms/charging"
	"github.com/evcorehq/reference-csms/chargingapi"
	"github.com/evcorehq/reference-csms/commandapi"
	"github.com/evcorehq/reference-csms/contract"
	"github.com/evcorehq/reference-csms/cost"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/decider/ocpp16"
	"github.com/evcorehq/reference-csms/decider/ocpp201"
	"github.com/evcorehq/reference-csms/decider/ocpp21"
	"github.com/evcorehq/reference-csms/engineapi"
	"github.com/evcorehq/reference-csms/payment"
	"github.com/evcorehq/reference-csms/paymentapi"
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

	// The commands go through sessions, which learns from their answers.
	sessions, stopSessions := startSessions(ctx, logger, engine)
	defer stopSessions()

	payments := payment.New(sessions, sessions, settings.PublicURL)

	tokens := postgres.NewTokenStore(conn)
	boots := postgres.NewBootStore(conn)
	answers := decider.New(tokens, boots)

	services, err := listen(
		ctx, settings,
		apiHandler(apis{
			tokens:   tokens,
			boots:    boots,
			engine:   sessions,
			charging: sessions,
			payments: paymentapi.NewHandler(
				payments, settings.WebPaymentSecret,
			),
		}),
		newDeciders(answers, parts{
			costs: costs, signers: signers,
			sessions: sessions, payments: payments,
			contracts: newContracts(settings.ContractProviderURL),
		}),
	)
	if err != nil {
		return err
	}

	return serve(ctx, logger, services...)
}

// parts holds what gives the answers next to the tokens and the boot answers.
type parts struct {
	costs     costs
	contracts ocpp21.Contracts
	sessions  *charging.Sessions
	payments  *payment.Payments
	signers   signers
}

// newDeciders returns the Decider service of each OCPP version.
func newDeciders(answers *decider.Decider, from parts) deciders {
	certificates := contract.NewChecker(from.signers.contractRoots)

	return deciders{
		ocpp16: ocpp16.NewServer(answers, from.signers.ocpp16),
		ocpp201: ocpp201.NewServer(answers, ocpp201.Services{
			Costs:        from.costs.ocpp201,
			Signer:       from.signers.ocpp201,
			V2GSigner:    from.signers.v2g201,
			Sessions:     from.sessions,
			Certificates: certificates,
			Contracts:    from.contracts,
		}),
		ocpp21: ocpp21.NewServer(answers, ocpp21.Services{
			Costs:        from.costs.ocpp21,
			Signer:       from.signers.ocpp21,
			V2GSigner:    from.signers.v2g,
			V2G20Signer:  from.signers.v2g20,
			Sessions:     from.sessions,
			Payments:     from.payments,
			Certificates: certificates,
			Contracts:    from.contracts,
		}),
	}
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

// newContracts returns what gives the contract certificates for an EV, or nil
// without the address of a provider.
//
//nolint:ireturn // the services hold interfaces
func newContracts(providerURL string) ocpp21.Contracts {
	if providerURL == "" {
		return nil
	}

	return contract.NewProvider(providerURL)
}

// startSessions starts the sending of the charging profiles, and returns the
// function that stops it.
func startSessions(
	ctx context.Context,
	logger *slog.Logger,
	engine grpc.ClientConnInterface,
) (*charging.Sessions, func()) {
	sessions := charging.New(engine)
	ctx, cancel := context.WithCancel(ctx)

	var running sync.WaitGroup

	running.Go(func() {
		sessions.Run(ctx, func(stationID string, err error) {
			if err != nil {
				logger.WarnContext(ctx, "charging profile not set",
					slog.String("station", stationID),
					slog.Any("error", err))
			}
		})
	})

	return sessions, func() {
		cancel()
		running.Wait()
	}
}

// signers holds what gets the Certificate Signing Requests of each OCPP version
// signed. Those of a Certificate Authority that is not set are nil.
type signers struct {
	ocpp16  ocpp16.Signer
	ocpp201 ocpp201.Signer
	ocpp21  ocpp21.Signer
	// v2g201 is for the V2G certificates of OCPP 2.0.1.
	v2g201 ocpp201.Signer
	// v2g is for the ones of OCPP 2.1.
	v2g ocpp21.Signer
	// v2g20 is for the ones of ISO 15118-20.
	v2g20 ocpp21.Signer
	// contractRoots holds the V2G Certificate Authority.
	contractRoots *x509.CertPool
}

// startSigners starts the renewal of the certificates of the stations, and
// returns the function that stops it.
func startSigners(
	ctx context.Context,
	logger *slog.Logger,
	settings settings,
	engine grpc.ClientConnInterface,
) (signers, func(), error) {
	//nolint:exhaustruct_v5 // each one is nil until its authority is set
	built := signers{}
	renewers := []*renewal.Renewer{}
	commands201 := command201.NewCommandServiceClient(engine)
	commands21 := command21.NewCommandServiceClient(engine)

	if settings.StationCACertFile != "" {
		authority, err := renewal.LoadAuthority(
			settings.StationCACertFile, settings.StationCAKeyFile,
		)
		if err != nil {
			return signers{}, nil, err //nolint:wrapcheck // it names the file
		}

		stations := admin.NewAdministrationServiceClient(engine)
		renewer16 := renewal.New(authority, stations,
			renewal.OCPP16(command16.NewCommandServiceClient(engine)))
		renewer201 := renewal.New(
			authority, stations, renewal.OCPP201(commands201),
		)
		renewer21 := renewal.New(
			authority, stations, renewal.OCPP21(commands21),
		)

		built.ocpp16 = renewer16
		built.ocpp201 = renewer201
		built.ocpp21 = renewer21
		renewers = append(renewers, renewer16, renewer201, renewer21)
	}

	if settings.V2GCACertFile != "" {
		authority, err := renewal.LoadAuthority(
			settings.V2GCACertFile, settings.V2GCAKeyFile,
		)
		if err != nil {
			return signers{}, nil, err //nolint:wrapcheck // it names the file
		}

		renewer201 := renewal.NewV2G(authority, renewal.V2G201(commands201))
		renewer := renewal.NewV2G(authority, renewal.V2G21(commands21))
		renewer20 := renewal.NewV2G(
			authority, renewal.V2G20For21(commands21),
		)

		built.v2g201 = renewer201
		built.v2g = renewer
		built.v2g20 = renewer20
		built.contractRoots = authority.Roots()

		renewers = append(renewers, renewer201, renewer, renewer20)
	}

	return built, runRenewers(ctx, logger, renewers), nil
}

// runRenewers runs the renewers until the function that it returns is called.
func runRenewers(
	ctx context.Context,
	logger *slog.Logger,
	renewers []*renewal.Renewer,
) func() {
	ctx, cancel := context.WithCancel(ctx)

	var running sync.WaitGroup

	for _, renewer := range renewers {
		running.Go(func() {
			renewer.Run(ctx, func(stationID string, err error) {
				reportRenewal(ctx, logger, stationID, err)
			})
		})
	}

	return func() {
		cancel()
		running.Wait()
	}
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

// apis holds what the HTTP API serves.
type apis struct {
	tokens   token.Store
	boots    boot.Store
	engine   grpc.ClientConnInterface
	charging chargingapi.Sessions
	payments http.Handler
}

// apiHandler returns the HTTP API: the token API under /tokens, the boot
// answers, the operator commands, the transaction limits and the payments under
// /stations, and the pages for a driver. Any other path goes to the token API,
// which answers 404 in JSON.
func apiHandler(served apis) http.Handler {
	chargingHandler := chargingapi.NewHandler(served.charging)

	mux := http.NewServeMux()
	mux.Handle("/", tokenapi.NewHandler(served.tokens))
	mux.Handle(bootapi.Path, bootapi.NewHandler(served.boots))
	mux.Handle("/stations/", commandapi.NewHandler(served.engine))
	mux.Handle(chargingapi.LimitPath, chargingHandler)
	mux.Handle(chargingapi.ProfilesPath, chargingHandler)
	mux.Handle(paymentapi.TerminalPath, served.payments)
	mux.Handle(paymentapi.WebPath, served.payments)
	mux.Handle(paymentapi.ReceiptPath, served.payments)

	return mux
}
