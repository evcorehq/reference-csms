//go:build !unit && !integration

package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/charging"
	"github.com/evcorehq/reference-csms/cost"
	"github.com/evcorehq/reference-csms/payment"
	"github.com/evcorehq/reference-csms/paymentapi"
	"github.com/evcorehq/reference-csms/token"
)

// lookup returns a getenv function over values, in place of os.Getenv.
func lookup(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestRunNoDatabase(t *testing.T) {
	t.Parallel()

	// Port 1 on the loopback address refuses the connection at once.
	getenv := lookup(map[string]string{
		envDatabaseURL: "postgres://csms@127.0.0.1:1/csms?connect_timeout=2",
	})

	var logs bytes.Buffer

	err := run(t.Context(), getenv, &logs)
	if err == nil {
		t.Fatal("run with no database: error = nil")
	}

	if logs.String() != "" {
		t.Errorf("run logged %q before it started", logs.String())
	}
}

// Without a Certificate Authority there is no signer. A file that does not
// exist stops the start.
func TestStartSigners(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)

	//nolint:exhaustruct_v5 // startSigners reads the files only
	none, stop, err := startSigners(t.Context(), logger, settings{}, nil)
	if none.ocpp16 != nil || none.ocpp201 != nil || none.ocpp21 != nil ||
		none.v2g != nil || none.v2g20 != nil ||
		none.contractRoots != nil || err != nil {
		t.Errorf("no files: signers %v, error %v; want neither", none, err)
	}

	stop()

	//nolint:exhaustruct_v5 // see above
	for _, missing := range []settings{
		{
			StationCACertFile: "missing.pem",
			StationCAKeyFile:  "missing.key",
		},
		{V2GCACertFile: "missing.pem", V2GCAKeyFile: "missing.key"},
	} {
		_, _, err = startSigners(t.Context(), logger, missing, nil)
		if err == nil {
			t.Errorf("missing files of %v: error = nil", missing)
		}
	}
}

// Each Certificate Authority gives its own signers.
func TestStartSigners_Authorities(t *testing.T) {
	t.Parallel()

	certificate, key := authorityFiles(t)

	//nolint:exhaustruct_v5 // startSigners reads the files only
	built, stop, err := startSigners(
		t.Context(), slog.New(slog.DiscardHandler), settings{
			StationCACertFile: certificate, StationCAKeyFile: key,
			V2GCACertFile: certificate, V2GCAKeyFile: key,
		}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	stop()

	if built.ocpp16 == nil || built.ocpp201 == nil || built.ocpp21 == nil ||
		built.v2g == nil || built.v2g20 == nil || built.contractRoots == nil {
		t.Errorf("signers = %v; want all of them", built)
	}
}

// authorityFiles writes the certificate and the key of a Certificate Authority.
//
//nolint:nonamedreturns // two names of the same type
func authorityFiles(t *testing.T) (certificate, key string) {
	t.Helper()

	signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:exhaustruct_v5 // a root certificate needs no more
	template := &x509.Certificate{
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	der, err := x509.CreateCertificate(
		rand.Reader, template, template, signer.Public(), signer,
	)
	if err != nil {
		t.Fatal(err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(signer)
	if err != nil {
		t.Fatal(err)
	}

	return write(t, "CERTIFICATE", der), write(t, "PRIVATE KEY", keyDER)
}

// write stores one PEM block and returns the name of the file.
func write(t *testing.T, kind string, der []byte) string {
	t.Helper()

	const private = 0o600

	name := filepath.Join(t.TempDir(), "ca.pem")
	block := &pem.Block{Type: kind, Headers: nil, Bytes: der}

	err := os.WriteFile(name, pem.EncodeToMemory(block), private)
	if err != nil {
		t.Fatal(err)
	}

	return name
}

// The log says how a renewal ended.
func TestReportRenewal(t *testing.T) {
	t.Parallel()

	for want, err := range map[string]error{
		"certificate renewed":     nil,
		"certificate not renewed": cost.ErrInvalidPrice,
	} {
		var logs bytes.Buffer

		reportRenewal(t.Context(),
			slog.New(slog.NewTextHandler(&logs, nil)), "CS001", err)

		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs = %q; want %q", logs.String(), want)
		}
	}
}

// Each path goes to its own API: a GET that none of them allows is 405, and an
// unknown receipt or QR code is 404.
func TestAPIHandler(t *testing.T) {
	t.Parallel()

	sessions := charging.New(nil)
	handler := apiHandler(apis{
		tokens:   new(token.MemoryStore),
		boots:    new(boot.MemoryStore),
		engine:   sessions,
		charging: sessions,
		payments: paymentapi.NewHandler(
			payment.New(sessions, sessions, ""), "",
		),
	})

	for target, want := range map[string]int{
		"/tokens":                           http.StatusOK,
		"/other":                            http.StatusNotFound,
		"/stations/CS001/transaction-limit": http.StatusMethodNotAllowed,
		"/stations/CS001/charging-profiles": http.StatusMethodNotAllowed,
		"/stations/CS001/payments":          http.StatusMethodNotAllowed,
		"/pay/CS001/1/00000000/1":           http.StatusNotFound,
		"/receipts/PSP-1":                   http.StatusNotFound,
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, target, nil,
		))

		if recorder.Code != want {
			t.Errorf("GET %s = %d; want %d", target, recorder.Code, want)
		}
	}
}

// Without a price no cost is known. A price that is no number stops the start.
func TestNewCosts(t *testing.T) {
	t.Parallel()

	costs, err := newCosts("", nil)
	if costs.ocpp201 != nil || costs.ocpp21 != nil || err != nil {
		t.Errorf("no price: costs %v, error %v; want neither", costs, err)
	}

	costs, err = newCosts("0.25", nil)
	if costs.ocpp201 == nil || costs.ocpp21 == nil || err != nil {
		t.Errorf("a price: costs %v, error %v; want costs", costs, err)
	}

	_, err = newCosts("cheap", nil)
	if !errors.Is(err, cost.ErrInvalidPrice) {
		t.Errorf("error = %v, want %v", err, cost.ErrInvalidPrice)
	}
}
