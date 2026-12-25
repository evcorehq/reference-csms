//go:build !unit && !integration

package engineapi_test

import (
	"context"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp16/command"
	"github.com/evcorehq/reference-csms/engineapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
)

const (
	testToken = "0123456789abcdef0123456789abcdef"
	ownerOnly = 0o600
	oneCall   = 1
	first     = 0
)

// engine is a Command API that keeps the Authorization of the last call.
type engine struct {
	command.UnimplementedCommandServiceServer

	seen chan []string
}

func (e *engine) ClearCache(
	ctx context.Context, _ *command.ClearCacheRequest,
) (*command.ClearCacheResponse, error) {
	e.seen <- metadata.ValueFromIncomingContext(ctx, "authorization")

	return new(command.ClearCacheResponse), nil
}

// serve starts an engine and returns it with its address.
func serve(t *testing.T, options ...grpc.ServerOption) (*engine, string) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(
		t.Context(), "tcp", "127.0.0.1:0",
	)
	if err != nil {
		t.Fatal(err)
	}

	served := new(engine)
	served.seen = make(chan []string, oneCall)

	server := grpc.NewServer(options...)
	command.RegisterCommandServiceServer(server, served)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	return served, listener.Addr().String()
}

// call sends a command over a connection of config and checks its token.
func call(t *testing.T, served *engine, config engineapi.Config) {
	t.Helper()

	conn, err := engineapi.Dial(config)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = conn.Close() }()

	_, err = command.NewCommandServiceClient(conn).ClearCache(
		t.Context(), new(command.ClearCacheRequest),
	)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"Bearer " + testToken}
	if got := <-served.seen; !slices.Equal(got, want) {
		t.Errorf("authorization = %q, want %q", got, want)
	}
}

func TestDial_SendsToken(t *testing.T) {
	t.Parallel()

	served, address := serve(t)

	call(t, served, engineapi.Config{
		Address: address, Token: testToken, CAFile: "",
	})
}

func TestDial_TLS(t *testing.T) {
	t.Parallel()

	// httptest has a certificate for 127.0.0.1.
	web := httptest.NewTLSServer(http.NotFoundHandler())
	defer web.Close()

	block := new(pem.Block)
	block.Type = "CERTIFICATE"
	block.Bytes = web.Certificate().Raw

	file := filepath.Join(t.TempDir(), "ca.pem")

	err := os.WriteFile(file, pem.EncodeToMemory(block), ownerOnly)
	if err != nil {
		t.Fatal(err)
	}

	served, address := serve(
		t, grpc.Creds(credentials.NewServerTLSFromCert(
			&web.TLS.Certificates[first],
		)),
	)

	call(t, served, engineapi.Config{
		Address: address, Token: testToken, CAFile: file,
	})
}

func TestDial_Errors(t *testing.T) {
	t.Parallel()

	empty := filepath.Join(t.TempDir(), "empty.pem")

	err := os.WriteFile(empty, nil, ownerOnly)
	if err != nil {
		t.Fatal(err)
	}

	config := engineapi.FromEnvironment(func(string) string { return "" })
	if config.Address != engineapi.DefaultAddress {
		t.Errorf("default address = %q", config.Address)
	}

	_, err = engineapi.Dial(config)
	if !errors.Is(err, engineapi.ErrNoToken) {
		t.Errorf("without a token: %v, want ErrNoToken", err)
	}

	config.Token = testToken

	for _, file := range []string{empty, empty + ".missing"} {
		config.CAFile = file

		_, err = engineapi.Dial(config)
		if err == nil {
			t.Errorf("with the CA file %s: no error", file)
		}
	}
}
