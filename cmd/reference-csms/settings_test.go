//go:build !functional && !integration

package main

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/evcorehq/reference-csms/engineapi"
)

// testURL is a database URL for tests that do not connect.
const testURL = "postgres://csms@db:5432/csms"

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

// engineConfig is the engine at address, with no token.
func engineConfig(address string) engineapi.Config {
	return engineapi.Config{Address: address, Token: "", CAFile: ""}
}

func TestReadSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want settings
	}{
		{
			name: "defaults",
			env:  map[string]string{envDatabaseURL: testURL},
			want: settings{
				DatabaseURL:              testURL,
				OperatorAPIListenAddress: ":8081",
				DeciderListenAddress:     ":8082",
				EngineAPI:                engineConfig("localhost:8080"),
				LogLevel:                 slog.LevelInfo,
			},
		},
		{
			name: "addresses",
			env: map[string]string{
				envDatabaseURL:              testURL,
				envOperatorAPIListenAddress: "127.0.0.1:9081",
				envDeciderListenAddress:     "127.0.0.1:9082",
				engineapi.EnvAddress:        "engine:8080",
			},
			want: settings{
				DatabaseURL:              testURL,
				OperatorAPIListenAddress: "127.0.0.1:9081",
				DeciderListenAddress:     "127.0.0.1:9082",
				EngineAPI:                engineConfig("engine:8080"),
				LogLevel:                 slog.LevelInfo,
			},
		},
		{
			name: "log level",
			env: map[string]string{
				envDatabaseURL: testURL,
				envLogLevel:    "debug",
			},
			want: settings{
				DatabaseURL:              testURL,
				OperatorAPIListenAddress: ":8081",
				DeciderListenAddress:     ":8082",
				EngineAPI:                engineConfig("localhost:8080"),
				LogLevel:                 slog.LevelDebug,
			},
		},
	}

	for _, test := range tests {
		got, err := readSettings(env(test.env))
		if err != nil || got != test.want {
			t.Errorf(
				"%s: readSettings = %+v, %v; want %+v, nil",
				test.name, got, err, test.want,
			)
		}
	}
}

func TestReadSettingsNoDatabaseURL(t *testing.T) {
	t.Parallel()

	_, err := readSettings(env(map[string]string{envLogLevel: "debug"}))
	if !errors.Is(err, errMissingDatabaseURL) {
		t.Errorf("readSettings error = %v, want %v", err, errMissingDatabaseURL)
	}
}

func TestReadSettingsBadLogLevel(t *testing.T) {
	t.Parallel()

	_, err := readSettings(env(map[string]string{
		envDatabaseURL: testURL,
		envLogLevel:    "loud",
	}))
	if err == nil {
		t.Error("readSettings with OCPP_LOG_LEVEL=loud: error = nil")
	}
}
