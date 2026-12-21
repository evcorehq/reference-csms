package main

import (
	"errors"
	"fmt"
	"log/slog"
)

// The names of the environment variables that hold the settings.
const (
	envDatabaseURL              = "OCPP_DATABASE_URL"
	envOperatorAPIListenAddress = "OCPP_OPERATOR_API_LISTEN_ADDRESS"
	envDeciderListenAddress     = "OCPP_DECIDER_LISTEN_ADDRESS"
	envEngineAPIAddress         = "OCPP_ENGINE_API_ADDRESS"
	envLogLevel                 = "OCPP_LOG_LEVEL"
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

// defaultEngineAPIAddress is the engine's API when OCPP_ENGINE_API_ADDRESS
// is not set: the engine's own default port, :8080, on this host.
const defaultEngineAPIAddress = "localhost:8080"

// errMissingDatabaseURL is returned when OCPP_DATABASE_URL is not set.
var errMissingDatabaseURL = errors.New(envDatabaseURL + " is required")

// settings are the settings of the reference CSMS. Each one changes
// infrastructure only.
type settings struct {
	// DatabaseURL is OCPP_DATABASE_URL.
	DatabaseURL string
	// OperatorAPIListenAddress is OCPP_OPERATOR_API_LISTEN_ADDRESS.
	OperatorAPIListenAddress string
	// DeciderListenAddress is OCPP_DECIDER_LISTEN_ADDRESS.
	DeciderListenAddress string
	// EngineAPIAddress is OCPP_ENGINE_API_ADDRESS.
	EngineAPIAddress string
	// LogLevel is OCPP_LOG_LEVEL.
	LogLevel slog.Level
}

// readSettings reads the settings through getenv.
func readSettings(getenv func(string) string) (settings, error) {
	read := settings{
		DatabaseURL:              getenv(envDatabaseURL),
		OperatorAPIListenAddress: getenv(envOperatorAPIListenAddress),
		DeciderListenAddress:     getenv(envDeciderListenAddress),
		EngineAPIAddress:         getenv(envEngineAPIAddress),
		LogLevel:                 slog.LevelInfo,
	}

	if read.OperatorAPIListenAddress == "" {
		read.OperatorAPIListenAddress = defaultOperatorAPIListenAddress
	}

	if read.DeciderListenAddress == "" {
		read.DeciderListenAddress = defaultDeciderListenAddress
	}

	if read.EngineAPIAddress == "" {
		read.EngineAPIAddress = defaultEngineAPIAddress
	}

	if read.DatabaseURL == "" {
		return settings{}, errMissingDatabaseURL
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
