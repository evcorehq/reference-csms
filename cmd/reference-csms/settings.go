package main

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/evcorehq/reference-csms/engineapi"
)

// The names of the environment variables that hold the settings.
const (
	envDatabaseURL              = "OCPP_DATABASE_URL"
	envOperatorAPIListenAddress = "OCPP_OPERATOR_API_LISTEN_ADDRESS"
	envDeciderListenAddress     = "OCPP_DECIDER_LISTEN_ADDRESS"
	envLogLevel                 = "OCPP_LOG_LEVEL"
	envStationCACertFile        = "OCPP_STATION_CA_CERT_FILE"
	envStationCAKeyFile         = "OCPP_STATION_CA_KEY_FILE"
	envPricePerKWh              = "OCPP_PRICE_PER_KWH"
	envV2GCACertFile            = "OCPP_V2G_CA_CERT_FILE"
	envV2GCAKeyFile             = "OCPP_V2G_CA_KEY_FILE"
	envPublicURL                = "OCPP_PUBLIC_URL"
	envContractProviderURL      = "OCPP_CONTRACT_PROVIDER_URL"
	//nolint:gosec // the name of the setting, not the secret
	envWebPaymentSecret = "OCPP_WEB_PAYMENT_SECRET"
)

// defaultOperatorAPIListenAddress is the address of the operator API (the
// token API and the operator commands) when OCPP_OPERATOR_API_LISTEN_ADDRESS
// is not set. The engine's API listens on :8080 and its gateway on :9000,
// so the three programs can run on one host.
const defaultOperatorAPIListenAddress = ":8081"

// defaultDeciderListenAddress is the address of the Decider service when
// OCPP_DECIDER_LISTEN_ADDRESS is not set. The engine reaches it through its
// own setting OCPP_DECIDER_ADDRESS.
const defaultDeciderListenAddress = ":8082"

// errMissingDatabaseURL is returned when OCPP_DATABASE_URL is not set.
var errMissingDatabaseURL = errors.New(envDatabaseURL + " is required")

// errHalfStationCA is returned when only one file of the Certificate Authority
// is set.
var errHalfStationCA = errors.New(
	envStationCACertFile + " and " + envStationCAKeyFile +
		" go together: set both, or neither",
)

// errHalfV2GCA is returned when only one file of the V2G Certificate Authority
// is set.
var errHalfV2GCA = errors.New(
	envV2GCACertFile + " and " + envV2GCAKeyFile +
		" go together: set both, or neither",
)

// settings are the settings of the reference CSMS. Each one changes
// infrastructure only.
type settings struct {
	// DatabaseURL is OCPP_DATABASE_URL.
	DatabaseURL string
	// OperatorAPIListenAddress is OCPP_OPERATOR_API_LISTEN_ADDRESS.
	OperatorAPIListenAddress string
	// DeciderListenAddress is OCPP_DECIDER_LISTEN_ADDRESS.
	DeciderListenAddress string
	// EngineAPI holds the settings of the engine's API.
	EngineAPI engineapi.Config
	// StationCACertFile is OCPP_STATION_CA_CERT_FILE.
	StationCACertFile string
	// StationCAKeyFile is OCPP_STATION_CA_KEY_FILE.
	StationCAKeyFile string
	// PricePerKWh is OCPP_PRICE_PER_KWH.
	PricePerKWh string
	// V2GCACertFile is OCPP_V2G_CA_CERT_FILE.
	V2GCACertFile string
	// V2GCAKeyFile is OCPP_V2G_CA_KEY_FILE.
	V2GCAKeyFile string
	// ContractProviderURL is OCPP_CONTRACT_PROVIDER_URL.
	ContractProviderURL string
	// PublicURL is OCPP_PUBLIC_URL.
	PublicURL string
	// WebPaymentSecret is OCPP_WEB_PAYMENT_SECRET.
	WebPaymentSecret string
	// LogLevel is OCPP_LOG_LEVEL.
	LogLevel slog.Level
}

// readSettings reads the settings through getenv.
func readSettings(getenv func(string) string) (settings, error) {
	read := settings{
		DatabaseURL:              getenv(envDatabaseURL),
		OperatorAPIListenAddress: getenv(envOperatorAPIListenAddress),
		DeciderListenAddress:     getenv(envDeciderListenAddress),
		EngineAPI:                engineapi.FromEnvironment(getenv),
		StationCACertFile:        getenv(envStationCACertFile),
		StationCAKeyFile:         getenv(envStationCAKeyFile),
		PricePerKWh:              getenv(envPricePerKWh),
		V2GCACertFile:            getenv(envV2GCACertFile),
		V2GCAKeyFile:             getenv(envV2GCAKeyFile),
		ContractProviderURL:      getenv(envContractProviderURL),
		PublicURL:                getenv(envPublicURL),
		WebPaymentSecret:         getenv(envWebPaymentSecret),
		LogLevel:                 slog.LevelInfo,
	}

	if read.OperatorAPIListenAddress == "" {
		read.OperatorAPIListenAddress = defaultOperatorAPIListenAddress
	}

	if read.DeciderListenAddress == "" {
		read.DeciderListenAddress = defaultDeciderListenAddress
	}

	if read.DatabaseURL == "" {
		return settings{}, errMissingDatabaseURL
	}

	if (read.StationCACertFile == "") != (read.StationCAKeyFile == "") {
		return settings{}, errHalfStationCA
	}

	if (read.V2GCACertFile == "") != (read.V2GCAKeyFile == "") {
		return settings{}, errHalfV2GCA
	}

	level := getenv(envLogLevel)
	if level == "" {
		return read, nil
	}

	err := read.LogLevel.UnmarshalText([]byte(level))
	if err != nil {
		return settings{}, fmt.Errorf("%s: %w", envLogLevel, err)
	}

	return read, nil
}
