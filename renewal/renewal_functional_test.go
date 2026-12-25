//go:build !unit && !integration

package renewal_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/ocpp16/command"
	"github.com/evcorehq/reference-csms/renewal"
	"google.golang.org/grpc"
)

const (
	stationID    = "CP001"
	serialNumber = "SN-0001"
	organization = "Example CPO"
	// authorityDays is how long the test Authority is valid, in days.
	authorityDays = 7
	day           = 24 * time.Hour
	// rsaBits is the length of a strong RSA key, and weakBits of a weak one.
	rsaBits  = 2048
	weakBits = 1024
	// private is the mode of the files.
	private = 0o600
	// oneReport is the buffer of a channel that carries one report.
	oneReport = 1
	// first is the index of the only entry of a list.
	first = 0
	// requestType is the PEM type of a Certificate Signing Request.
	requestType = "CERTIFICATE REQUEST"
)

// The answers of a Charge Point.
const (
	signedAccepted = command.
			CertificateSignedStatusEnumType_CERTIFICATE_SIGNED_STATUS_ENUM_TYPE_ACCEPTED
	signedRejected = command.
			CertificateSignedStatusEnumType_CERTIFICATE_SIGNED_STATUS_ENUM_TYPE_REJECTED
)

var errEngine = errors.New("engine down")

// engine is the engine of the tests: it knows the certificate subject of one
// station, and keeps the last certificate chain that it got.
type engine struct {
	subject    *admin.CertificateSubject
	stationErr error
	signedErr  error
	chains     chan string
	status     command.CertificateSignedStatusEnumType
}

func newEngine() *engine {
	return &engine{
		subject: &admin.CertificateSubject{
			SerialNumber: serialNumber, OrganizationName: organization,
		},
		stationErr: nil,
		signedErr:  nil,
		chains:     make(chan string, oneReport),
		status:     signedAccepted,
	}
}

func (e *engine) GetStation(
	context.Context, *admin.GetStationRequest, ...grpc.CallOption,
) (*admin.GetStationResponse, error) {
	//nolint:exhaustruct_v5 // the Renewer reads the certificate subject only
	station := &admin.Station{
		StationId: stationID, CertificateSubject: e.subject,
	}

	return &admin.GetStationResponse{Station: station}, e.stationErr
}

func (e *engine) CertificateSigned(
	_ context.Context,
	request *command.CertificateSignedRequest,
	_ ...grpc.CallOption,
) (*command.CertificateSignedResponse, error) {
	if e.signedErr != nil {
		return nil, e.signedErr
	}

	e.chains <- request.GetCertificateChain()

	return &command.CertificateSignedResponse{Status: e.status}, nil
}

// curveKey returns a new key on the P-256 curve.
func curveKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return key
}

// rsaKey returns a new RSA key.
func rsaKey(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}

	return key
}

// files are the names of the two files of an Authority.
type files struct {
	certificate, key string
}

// authorityFiles writes the certificate and the key of an Authority.
func authorityFiles(t *testing.T, key crypto.Signer, isCA bool) files {
	t.Helper()

	//nolint:exhaustruct_v5 // a root certificate needs no more
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(authorityDays),
		Subject:               pkix.Name{CommonName: "Test root"},
		NotBefore:             time.Now().Add(-day),
		NotAfter:              time.Now().Add(authorityDays * day),
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  isCA,
	}

	der, err := x509.CreateCertificate(
		rand.Reader, template, template, key.Public(), key,
	)
	if err != nil {
		t.Fatal(err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()

	return files{
		certificate: write(
			t, filepath.Join(dir, "ca.pem"), "CERTIFICATE", der,
		),
		key: write(t, filepath.Join(dir, "ca.key"), "PRIVATE KEY", keyDER),
	}
}

// write stores one PEM block and returns the name of the file.
func write(t *testing.T, name, kind string, der []byte) string {
	t.Helper()

	err := os.WriteFile(name, []byte(encode(kind, der)), private)
	if err != nil {
		t.Fatal(err)
	}

	return name
}

func encode(kind string, der []byte) string {
	return string(pem.EncodeToMemory(
		&pem.Block{Type: kind, Headers: nil, Bytes: der},
	))
}

// load returns the Authority with the key.
func load(t *testing.T, key crypto.Signer) *renewal.Authority {
	t.Helper()

	names := authorityFiles(t, key, true)

	authority, err := renewal.LoadAuthority(names.certificate, names.key)
	if err != nil {
		t.Fatal(err)
	}

	return authority
}

// csr returns a Certificate Signing Request in PEM.
func csr(t *testing.T, key crypto.Signer, serial, owner string) string {
	t.Helper()

	//nolint:exhaustruct_v5 // a request needs a subject only
	der, err := x509.CreateCertificateRequest(
		rand.Reader, &x509.CertificateRequest{
			Subject: pkix.Name{
				CommonName: serial, Organization: []string{owner},
			},
		}, key,
	)
	if err != nil {
		t.Fatal(err)
	}

	return encode(requestType, der)
}

// run starts the Renewer and returns the channel of its reports.
func run(t *testing.T, renewer *renewal.Renewer) <-chan error {
	t.Helper()

	reports := make(chan error, oneReport)

	go renewer.Run(t.Context(), func(_ string, err error) { reports <- err })

	return reports
}

// The Charge Point gets a certificate for its own key and subject, which the
// Authority signed, as a client certificate (use case A02).
func TestRenewer(t *testing.T) {
	t.Parallel()

	for name, authorityKey := range map[string]crypto.Signer{
		"ECDSA authority": curveKey(t),
		"RSA authority":   rsaKey(t, rsaBits),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			key := curveKey(t)
			got := renewed(t, load(t, authorityKey), key)

			checkSignature(t, got, authorityKey.Public())
			checkSubject(t, got, key)
			checkUse(t, got)
		})
	}
}

// The CertificateSignedRequest gets the requestId of the
// SignCertificateRequest (OCPP 2.1, A02.FR.25), or none.
func TestSignRequest(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]*int32{
		"requestId": new(int32), "no requestId": nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := sentRequestID(t, want); got != want {
				t.Errorf("requestID = %v, want %v", got, want)
			}
		})
	}
}

// sentRequestID signs a request with this requestId and returns the one that
// the Sender gets.
func sentRequestID(t *testing.T, requestID *int32) *int32 {
	t.Helper()

	got := make(chan *int32, oneReport)
	renewer := renewal.New(load(t, curveKey(t)), newEngine(), func(
		_ context.Context, _, _ string, requestID *int32,
	) (bool, error) {
		got <- requestID

		return true, nil
	})
	reports := run(t, renewer)

	err := renewer.SignRequest(t.Context(), stationID,
		csr(t, curveKey(t), serialNumber, organization), requestID)
	if err != nil {
		t.Fatalf("SignRequest error = %v", err)
	}

	err = <-reports
	if err != nil {
		t.Errorf("report = %v, want nil", err)
	}

	return <-got
}

// renewed returns the certificate that the Charge Point gets for its key. The
// chain holds nothing else, because the Authority is a root.
func renewed(
	t *testing.T, authority *renewal.Authority, key *ecdsa.PrivateKey,
) *x509.Certificate {
	t.Helper()

	fake := newEngine()
	renewer := renewal.New(authority, fake, renewal.OCPP16(fake))
	reports := run(t, renewer)

	err := renewer.SignCertificate(t.Context(), stationID,
		csr(t, key, serialNumber, organization))
	if err != nil {
		t.Fatalf("SignCertificate error = %v", err)
	}

	block, rest := pem.Decode([]byte(<-fake.chains))
	if block == nil || string(rest) != "" {
		t.Fatal("the chain is not one certificate")
	}

	err = <-reports
	if err != nil {
		t.Errorf("report = %v, want nil", err)
	}

	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	return certificate
}

// checkSignature checks that the key of the Authority signed the certificate.
func checkSignature(
	t *testing.T, got *x509.Certificate, authority crypto.PublicKey,
) {
	t.Helper()

	//nolint:exhaustruct_v5 // CheckSignature reads the public key only
	parent := &x509.Certificate{PublicKey: authority}

	err := parent.CheckSignature(
		got.SignatureAlgorithm, got.RawTBSCertificate, got.Signature,
	)
	if err != nil {
		t.Errorf("signature: %v", err)
	}
}

// checkSubject checks the key and the subject of the certificate.
func checkSubject(
	t *testing.T, got *x509.Certificate, key *ecdsa.PrivateKey,
) {
	t.Helper()

	if !key.PublicKey.Equal(got.PublicKey) {
		t.Error("the certificate is for another key")
	}

	if got.Subject.CommonName != serialNumber ||
		got.Subject.Organization[first] != organization {
		t.Errorf("subject = %v, want the one of the request", got.Subject)
	}
}

// checkUse checks what the certificate is for, and that it does not outlive
// its Authority.
func checkUse(t *testing.T, got *x509.Certificate) {
	t.Helper()

	if got.IsCA || got.ExtKeyUsage[first] != x509.ExtKeyUsageClientAuth {
		t.Error("want a client certificate that is no authority")
	}

	now := time.Now()
	if now.Before(got.NotBefore) ||
		got.NotAfter.After(now.Add(authorityDays*day)) {
		t.Errorf("valid from %v to %v", got.NotBefore, got.NotAfter)
	}
}

// A V2G certificate is one of a server, below the root of the Authority. Its
// subject is not compared with the one of the station.
func TestNewV2G(t *testing.T) {
	t.Parallel()

	chains := make(chan string, oneReport)
	authority := load(t, curveKey(t))
	renewer := renewal.NewV2G(authority, func(
		_ context.Context, _, chain string, _ *int32,
	) (bool, error) {
		chains <- chain

		return true, nil
	})
	_ = run(t, renewer)

	err := renewer.SignRequest(t.Context(), stationID,
		csr(t, curveKey(t), "SECC", "Other CPO"), nil)
	if err != nil {
		t.Fatalf("SignRequest error = %v", err)
	}

	block, _ := pem.Decode([]byte(<-chains))

	got, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:exhaustruct_v5 // Verify needs no more
	_, err = got.Verify(x509.VerifyOptions{
		Roots:     authority.Roots(),
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	if err != nil {
		t.Errorf("Verify = %v; want a server certificate of the root", err)
	}
}

// "The applicable Certification Authority SHALL check the information in the
// CSR" (use case A02).
func TestRenewer_refuses(t *testing.T) {
	t.Parallel()

	key := curveKey(t)
	good := csr(t, key, serialNumber, organization)

	for name, test := range map[string]struct {
		subject *admin.CertificateSubject
		csr     string
	}{
		"no PEM":           {newEngine().subject, "MIIB"},
		"two requests":     {newEngine().subject, good + good},
		"another PEM type": {newEngine().subject, encode("CERTIFICATE", nil)},
		"no request":       {newEngine().subject, encode(requestType, nil)},
		"weak key": {
			newEngine().subject,
			csr(t, rsaKey(t, weakBits), serialNumber, organization),
		},
		"another serial number": {
			newEngine().subject, csr(t, key, "SN-0002", organization),
		},
		"another organization": {
			newEngine().subject, csr(t, key, serialNumber, "Other CPO"),
		},
		"station without subject": {nil, good},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := newEngine()
			fake.subject = test.subject

			err := renewal.New(nil, fake, nil).
				SignCertificate(t.Context(), stationID, test.csr)
			if !errors.Is(err, renewal.ErrRefused) {
				t.Errorf("error = %v, want ErrRefused", err)
			}
		})
	}
}

// When the engine does not say who the station is, nothing is signed.
func TestRenewer_engineDown(t *testing.T) {
	t.Parallel()

	fake := newEngine()
	fake.stationErr = errEngine

	err := renewal.New(nil, fake, nil).SignCertificate(t.Context(), stationID,
		csr(t, curveKey(t), serialNumber, organization))
	if !errors.Is(err, errEngine) || errors.Is(err, renewal.ErrRefused) {
		t.Errorf("error = %v, want the error of the engine", err)
	}
}

// Run reports a certificate that did not reach the Charge Point, or that the
// Charge Point rejected (A02.FR.07).
func TestRenewer_reports(t *testing.T) {
	t.Parallel()

	rejecting := newEngine()
	rejecting.status = signedRejected

	unreachable := newEngine()
	unreachable.signedErr = errEngine

	for name, fake := range map[string]*engine{
		"rejected": rejecting, "not sent": unreachable,
	} {
		renewer := renewal.New(
			load(t, curveKey(t)), fake, renewal.OCPP16(fake),
		)
		reports := run(t, renewer)

		err := renewer.SignCertificate(t.Context(), stationID,
			csr(t, curveKey(t), serialNumber, organization))
		if err != nil {
			t.Fatalf("%s: SignCertificate error = %v", name, err)
		}

		if <-reports == nil {
			t.Errorf("%s: report = nil, want the reason", name)
		}
	}
}

// An Authority needs the certificate of a Certificate Authority, and its key.
func TestLoadAuthority_refuses(t *testing.T) {
	t.Parallel()

	leaf := authorityFiles(t, curveKey(t), false)

	_, err := renewal.LoadAuthority(leaf.certificate, leaf.key)
	if !errors.Is(err, renewal.ErrNotAuthority) {
		t.Errorf("leaf certificate: error = %v, want ErrNotAuthority", err)
	}

	one := authorityFiles(t, curveKey(t), true)
	other := authorityFiles(t, curveKey(t), true)

	_, err = renewal.LoadAuthority(one.certificate, other.key)
	if err == nil {
		t.Error("key of another certificate: error = nil")
	}
}
