package main

import (
	"errors"
	"fmt"
	"log/slog"
)

// The names of the environment variables that hold the settings.
const (
	envDatabaseURL      = "OCPP_DATABASE_URL"
	envAPIListenAddress = "OCPP_API_LISTEN_ADDRESS"
	envLogLevel         = "OCPP_LOG_LEVEL"
)

// defaultAPIListenAddress is the address of the token API when
// OCPP_API_LISTEN_ADDRESS is not set. The engine's API listens on :8080
// and its gateway on :9000, so the three programs can run on one host.
const defaultAPIListenAddress = ":8081"

// errMissingDatabaseURL is returned when OCPP_DATABASE_URL is not set.
var errMissingDatabaseURL = errors.New(envDatabaseURL + " is required")

// settings are the settings of the reference CSMS. Each one changes
// infrastructure only.
type settings struct {
	// DatabaseURL is OCPP_DATABASE_URL.
	DatabaseURL string
	// APIListenAddress is OCPP_API_LISTEN_ADDRESS.
	APIListenAddress string
	// LogLevel is OCPP_LOG_LEVEL.
	LogLevel slog.Level
}

// readSettings reads the settings through getenv.
func readSettings(getenv func(string) string) (settings, error) {
	read := settings{
		DatabaseURL:      getenv(envDatabaseURL),
		APIListenAddress: getenv(envAPIListenAddress),
		LogLevel:         slog.LevelInfo,
	}

	if read.APIListenAddress == "" {
		read.APIListenAddress = defaultAPIListenAddress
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
