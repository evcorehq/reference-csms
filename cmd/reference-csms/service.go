package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	decider16 "github.com/evcorehq/ocppapi/ocpp16/decider"
	decider201 "github.com/evcorehq/ocppapi/ocpp201/decider"
	decider21 "github.com/evcorehq/ocppapi/ocpp21/decider"
	"google.golang.org/grpc"
)

// service is one server of the program on its listener.
type service struct {
	// serve serves on listener until stop is called or it fails.
	serve func(listener net.Listener) error
	// stop stops the server and waits for the requests in progress, until
	// ctx ends.
	stop func(ctx context.Context) error
	// listener is where the server listens.
	listener net.Listener
	// name names the server in the logs and in errors.
	name string
}

// httpService returns the service of handler on listener.
func httpService(
	ctx context.Context,
	name string,
	listener net.Listener,
	handler http.Handler,
) service {
	//nolint:exhaustruct_v5 // the zero values of the other fields are right
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	return service{
		serve: func(listener net.Listener) error {
			err := server.Serve(listener)
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}

			return err //nolint:wrapcheck // serve wraps it with the name
		},
		stop:     server.Shutdown,
		listener: listener,
		name:     name,
	}
}

// deciders holds the Decider service of each OCPP version.
type deciders struct {
	ocpp16  decider16.DeciderServiceServer
	ocpp201 decider201.DeciderServiceServer
	ocpp21  decider21.DeciderServiceServer
}

// deciderService returns the service of the Deciders on listener.
func deciderService(
	listener net.Listener,
	answers deciders,
) service {
	server := grpc.NewServer()
	decider16.RegisterDeciderServiceServer(server, answers.ocpp16)
	decider201.RegisterDeciderServiceServer(server, answers.ocpp201)
	decider21.RegisterDeciderServiceServer(server, answers.ocpp21)

	return service{
		serve: server.Serve,
		stop: func(ctx context.Context) error {
			stopped := make(chan struct{})

			go func() {
				server.GracefulStop()
				close(stopped)
			}()

			select {
			case <-stopped:
				return nil
			case <-ctx.Done():
				server.Stop()

				return fmt.Errorf("stop: %w", ctx.Err())
			}
		},
		listener: listener,
		name:     "decider",
	}
}

// serve runs services until ctx ends or one of them stops, then stops them
// all and returns every error they reported. It logs when it starts, with
// the address of each service, and when it stops.
func serve(
	ctx context.Context,
	logger *slog.Logger,
	services ...service,
) error {
	ended := start(ctx, logger, services)
	waiting := len(services)
	errs := []error{}

	select {
	case err := <-ended:
		errs = append(errs, err)
		waiting--
	case <-ctx.Done():
	}

	stopCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx), shutdownTimeout,
	)
	defer cancel()

	errs = append(errs, stop(stopCtx, services)...)

	for range waiting {
		errs = append(errs, <-ended)
	}

	err := errors.Join(errs...)
	if err != nil {
		return err
	}

	logger.InfoContext(stopCtx, "reference CSMS stopped")

	return nil
}

// start runs each service in its own goroutine and logs the start. The
// channel it returns carries the result of each service's serve, named.
func start(
	ctx context.Context,
	logger *slog.Logger,
	services []service,
) <-chan error {
	ended := make(chan error, len(services))
	attrs := make([]any, len(services))

	for index, svc := range services {
		go func() {
			err := svc.serve(svc.listener)
			if err != nil {
				err = fmt.Errorf("%s: %w", svc.name, err)
			}

			ended <- err
		}()

		attrs[index] = slog.String(svc.name, svc.listener.Addr().String())
	}

	logger.InfoContext(ctx, "reference CSMS started", attrs...)

	return ended
}

// stop stops each service and returns the errors of those that fail.
func stop(ctx context.Context, services []service) []error {
	errs := []error{}

	for _, svc := range services {
		err := svc.stop(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", svc.name, err))
		}
	}

	return errs
}
