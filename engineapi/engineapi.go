// Package engineapi connects a program to the APIs of the evcore OCPP engine
// over gRPC.
//
// The engine asks for a token with each request (evcorehq/ocpp, ADR 0034).
// Its APIs have TLS when the operator gives them a certificate.
package engineapi

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// The environment variables that [FromEnvironment] reads.
const (
	EnvAddress = "OCPP_ENGINE_API_ADDRESS"
	EnvToken   = "OCPP_ENGINE_API_TOKEN" //nolint:gosec // only the name
	EnvCAFile  = "OCPP_ENGINE_API_CA_FILE"
)

// DefaultAddress is the engine's own default port on this host.
const DefaultAddress = "localhost:8080"

// ErrNoToken is returned by [Dial] when the token is empty.
var ErrNoToken = errors.New(EnvToken + " is required")

// errNoCertificate reports a CA file without a PEM certificate.
var errNoCertificate = errors.New("holds no PEM certificate")

// Config says where the APIs of the engine are, and how to reach them.
type Config struct {
	// Address is the address of the APIs, as host:port.
	Address string
	// Token is the token of the APIs: the engine's OCPP_API_TOKEN.
	Token string
	// CAFile names a PEM file with the certificates of the CAs that signed
	// the certificate of the engine. It turns on TLS. Empty: no TLS.
	CAFile string
}

// FromEnvironment reads a Config through getenv, which is usually [os.Getenv].
// The default of the address is [DefaultAddress].
func FromEnvironment(getenv func(string) string) Config {
	return Config{
		Address: cmp.Or(getenv(EnvAddress), DefaultAddress),
		Token:   getenv(EnvToken),
		CAFile:  getenv(EnvCAFile),
	}
}

// Dial returns a connection that sends the token with each call. It opens the
// connection at the first call, as [grpc.NewClient] does. The caller closes it.
func Dial(config Config) (*grpc.ClientConn, error) {
	if config.Token == "" {
		return nil, ErrNoToken
	}

	security, err := transport(config.CAFile)
	if err != nil {
		return nil, err
	}

	conn, err := grpc.NewClient(
		config.Address,
		grpc.WithTransportCredentials(security),
		grpc.WithPerRPCCredentials(token(config.Token)),
	)
	if err != nil {
		return nil, fmt.Errorf("engine API: %w", err)
	}

	return conn, nil
}

// transport returns TLS that trusts the CAs in file, or no TLS when file is
// empty.
//
//nolint:ireturn // the credentials depend on the setting.
func transport(file string) (credentials.TransportCredentials, error) {
	if file == "" {
		return insecure.NewCredentials(), nil
	}

	content, err := os.ReadFile(file) //nolint:gosec // the operator names it
	if err != nil {
		return nil, fmt.Errorf("%s: %w", EnvCAFile, err)
	}

	config := new(tls.Config)
	config.MinVersion = tls.VersionTLS12
	config.RootCAs = x509.NewCertPool()

	if !config.RootCAs.AppendCertsFromPEM(content) {
		return nil, fmt.Errorf("%s: %s %w", EnvCAFile, file, errNoCertificate)
	}

	return credentials.NewTLS(config), nil
}

// token sends itself with each call.
type token string

// GetRequestMetadata implements [credentials.PerRPCCredentials].
func (t token) GetRequestMetadata(
	context.Context, ...string,
) (map[string]string, error) {
	return map[string]string{"authorization": "Bearer " + string(t)}, nil
}

// RequireTransportSecurity implements [credentials.PerRPCCredentials]. The
// operator chooses whether the engine has TLS.
func (token) RequireTransportSecurity() bool { return false }
