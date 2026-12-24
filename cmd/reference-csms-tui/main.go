// Command reference-csms-tui shows what the evcore OCPP engine does, in the
// terminal: the Charge Points, their connectors and transactions, and each
// event as it arrives.
//
// It reads the engine's Events API and has no database and no server of its
// own, so it runs beside the reference CSMS or without it. It reads its
// settings from the environment:
//
//	OCPP_ENGINE_API_ADDRESS
//	                   Optional. The engine's API, as host:port (gRPC, no
//	                   TLS). The default is localhost:8080, the engine's
//	                   own default.
//	OCPP_OPERATOR_API_ADDRESS
//	                   Optional. The HTTP API of the reference CSMS, as
//	                   host:port, where the commands go. The default is
//	                   localhost:8081, its own default. Without it, the
//	                   screens still work.
//	NO_COLOR           Optional. Any value turns the colors off. Every
//	                   status also has a symbol and its name.
//
// When the engine stops, the program waits for it, and goes on after the
// last event it got. Press q to quit.
package main

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/reference-csms/internal/tui"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// exitFailure is the exit code when the program fails.
const exitFailure = 1

// The environment variables that hold the settings.
const (
	envEngineAPIAddress   = "OCPP_ENGINE_API_ADDRESS"
	envOperatorAPIAddress = "OCPP_OPERATOR_API_ADDRESS"
)

// The defaults are the default ports of the engine and of the reference
// CSMS, on this host.
const (
	defaultEngineAPIAddress   = "localhost:8080"
	defaultOperatorAPIAddress = "localhost:8081"
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM,
	)

	err := run(ctx, os.Getenv)

	stop()

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "reference-csms-tui:", err)

		os.Exit(exitFailure)
	}
}

// run shows the TUI until the user quits or ctx ends. Tests pass options
// that replace the terminal.
func run(
	ctx context.Context,
	getenv func(string) string,
	options ...tea.ProgramOption,
) error {
	address := cmp.Or(getenv(envEngineAPIAddress), defaultEngineAPIAddress)
	operator := tui.NewOperator(
		cmp.Or(getenv(envOperatorAPIAddress), defaultOperatorAPIAddress),
	)

	engine, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return fmt.Errorf("engine API: %w", err)
	}

	defer func() { _ = engine.Close() }()

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream := tui.NewStream(events.NewEventsServiceClient(engine))
	go stream.Follow(streamCtx)

	program := tea.NewProgram(
		tui.NewModel(stream, operator, address, time.Now()), options...,
	)

	go func() {
		<-streamCtx.Done()
		program.Quit()
	}()

	_, err = program.Run()
	if err != nil {
		return fmt.Errorf("terminal: %w", err)
	}

	return nil
}
