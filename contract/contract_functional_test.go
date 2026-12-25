//go:build !unit && !integration

package contract_test

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/contract"
	"golang.org/x/crypto/ocsp"
)

const (
	emaid = "NL-ABC-C00000001-X"
	hour  = time.Hour

	rootName = "Root"
	subName  = "Sub CA"
)

// authority signs certificates and OCSP responses.
type authority struct {
	certificate *x509.Certificate
	key         *ecdsa.PrivateKey
}

// issue returns a certificate signed by a, or by itself when a is nil.
//
//nolint:revive // a certificate is a CA or not
func (a *authority) issue(
	t *testing.T, name string, isCA bool, end time.Time, responder string,
) *authority {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             time.Now().Add(-2 * hour),
		NotAfter:              end,
		IsCA:                  isCA,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature,
	}
	if isCA {
		template.KeyUsage |= x509.KeyUsageCertSign
	}

	if responder != "" {
		template.OCSPServer = []string{responder}
	}

	parent, signer := template, key
	if a != nil {
		parent, signer = a.certificate, a.key
	}

	der, err := x509.CreateCertificate(
		rand.Reader, template, parent, key.Public(), signer,
	)
	if err != nil {
		t.Fatal(err)
	}

	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	return &authority{certificate: certificate, key: key}
}

// respond starts an OCSP responder of a that answers status. The function that
// it returns sets the authority, and the certificate in the response or nil.
func respond(
	t *testing.T, status int,
) (string, func(*authority, *x509.Certificate)) {
	t.Helper()

	var (
		signer   *authority
		included *x509.Certificate
	)

	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			body, _ := io.ReadAll(request.Body)

			asked, err := ocsp.ParseRequest(body)
			if err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)

				return
			}

			answer, err := ocsp.CreateResponse(
				signer.certificate, signer.certificate, ocsp.Response{
					Status:       status,
					SerialNumber: asked.SerialNumber,
					IssuerHash:   asked.HashAlgorithm,
					ThisUpdate:   time.Now().Add(-hour),
					NextUpdate:   time.Now().Add(hour),
					RevokedAt:    time.Now().Add(-hour),
					Certificate:  included,
				}, signer.key,
			)
			if err != nil {
				http.Error(writer, err.Error(),
					http.StatusInternalServerError)

				return
			}

			_, _ = writer.Write(answer)
		},
	))
	t.Cleanup(server.Close)

	return server.URL, func(a *authority, certificate *x509.Certificate) {
		signer, included = a, certificate
	}
}

func encode(chain ...*authority) string {
	var text bytes.Buffer

	for _, one := range chain {
		_ = pem.Encode(&text, &pem.Block{
			Type: "CERTIFICATE", Bytes: one.certificate.Raw,
		})
	}

	return text.String()
}

func roots(root *authority) *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(root.certificate)

	return pool
}

// The CSMS checks the chain up to its root and asks the OCSP responder of the
// contract certificate (C07.FR.05 and C07.FR.14 to C07.FR.17).
func TestCheckChain(t *testing.T) {
	t.Parallel()

	later := time.Now().Add(hour)

	for name, test := range map[string]struct {
		end    time.Time
		want   error
		emaid  string
		status int
	}{
		"good":     {later, nil, "nlabcc00000001x", ocsp.Good},
		"no eMAID": {later, nil, "", ocsp.Good},
		"revoked":  {later, contract.ErrRevoked, emaid, ocsp.Revoked},
		"unknown":  {later, contract.ErrUnverified, emaid, ocsp.Unknown},
		"expired": {
			time.Now().Add(-hour), contract.ErrExpired, emaid, ocsp.Good,
		},
		"another eMAID": {
			later, contract.ErrUnverified, "NL-XYZ", ocsp.Good,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root, chain := contractOf(t, test.end, test.status)

			err := contract.NewChecker(roots(root)).CheckChain(
				t.Context(), chain, test.emaid,
			)
			if !errors.Is(err, test.want) {
				t.Errorf("CheckChain = %v; want %v", err, test.want)
			}
		})
	}

	_, chain := contractOf(t, later, ocsp.Good)

	err := contract.NewChecker(nil).CheckChain(t.Context(), chain, emaid)
	if !errors.Is(err, contract.ErrUnverified) {
		t.Errorf("CheckChain without roots = %v; want ErrUnverified", err)
	}
}

// contractOf returns the chain of a contract certificate, whose responder
// answers status, and its root.
func contractOf(
	t *testing.T, end time.Time, status int,
) (*authority, string) {
	t.Helper()

	var self *authority

	later := time.Now().Add(hour)
	responder, signWith := respond(t, status)
	root := self.issue(t, rootName, true, later, "")
	sub := root.issue(t, subName, true, later, "")
	leaf := sub.issue(t, emaid, false, end, responder)

	signWith(sub, nil)

	return root, encode(leaf, sub)
}

// The signer of an OCSP response is the issuer of the certificate, which can
// put its own certificate in the response, or a responder with a certificate
// from that issuer (RFC 6960, section 4.2.2.2). Nobody else can vouch for it.
func TestCheckChain_Signer(t *testing.T) {
	t.Parallel()

	var self *authority

	later := time.Now().Add(hour)
	responder, signWith := respond(t, ocsp.Good)
	root := self.issue(t, rootName, true, later, "")
	sub := root.issue(t, subName, true, later, "")
	leaf := sub.issue(t, emaid, false, later, responder)
	checker := contract.NewChecker(roots(root))

	for _, test := range []struct {
		signer   *authority
		want     error
		name     string
		included bool
	}{
		{sub, nil, "issuer", false},
		{sub, nil, "issuer with its certificate", true},
		{sub.issue(t, "OCSP", false, later, ""), nil, "delegate", true},
		{
			self.issue(t, subName, true, later, ""),
			contract.ErrUnverified, "stranger with a certificate", true,
		},
		{
			self.issue(t, subName, true, later, ""),
			contract.ErrUnverified, "stranger", false,
		},
	} {
		signWith(test.signer, nil)

		if test.included {
			signWith(test.signer, test.signer.certificate)
		}

		err := checker.CheckChain(t.Context(), encode(leaf, sub), emaid)
		if !errors.Is(err, test.want) {
			t.Errorf("%s: CheckChain = %v; want %v", test.name, err, test.want)
		}
	}
}

// A chain that is no PEM, and a contract certificate without a responder, are
// not verified (C07.FR.17).
func TestCheckChain_Unreadable(t *testing.T) {
	t.Parallel()

	var self *authority

	root := self.issue(t, rootName, true, time.Now().Add(hour), "")
	leaf := root.issue(t, emaid, false, time.Now().Add(hour), "")

	for _, chain := range []string{
		"", "text", encode(leaf),
		"-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n",
	} {
		err := contract.NewChecker(roots(root)).
			CheckChain(t.Context(), chain, emaid)
		if !errors.Is(err, contract.ErrUnverified) {
			t.Errorf("CheckChain(%.20q) = %v; want ErrUnverified", chain, err)
		}
	}
}

// hashes returns the hash data of certificate, as a station calculates it.
func hashes(
	certificate, issuer *x509.Certificate, responder string,
) *types.OCSPRequestDataType {
	name := sha256.Sum256(issuer.RawSubject)
	key := sha256.Sum256(issuer.SubjectKeyId)

	return &types.OCSPRequestDataType{
		HashAlgorithm:  types.HashAlgorithmEnumType_HASH_ALGORITHM_ENUM_TYPE_SHA256,
		IssuerNameHash: hex.EncodeToString(name[:]),
		IssuerKeyHash:  hex.EncodeToString(key[:]),
		SerialNumber:   certificate.SerialNumber.Text(16),
		ResponderUrl:   responder,
	}
}

// The CSMS asks the responder of the hash data (C07.FR.05), and gives a station
// the response in DER and base64 (M06.FR.03 and M06.FR.09), also when the
// certificate is revoked.
func TestHashes(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]error{
		ocsp.Good: nil, ocsp.Revoked: contract.ErrRevoked,
	} {
		responder, signWith := respond(t, status)

		var self *authority

		root := self.issue(t, rootName, true, time.Now().Add(hour), "")
		leaf := root.issue(t, emaid, false, time.Now().Add(hour), responder)
		data := hashes(leaf.certificate, root.certificate, responder)

		signWith(root, nil)

		err := contract.NewChecker(nil).CheckHashes(
			t.Context(), []*types.OCSPRequestDataType{data},
		)
		if !errors.Is(err, want) {
			t.Errorf("CheckHashes = %v; want %v", err, want)
		}

		checkStatus(t, data, root.certificate, status)
	}
}

// checkStatus checks the OCSP response for data.
func checkStatus(
	t *testing.T,
	data *types.OCSPRequestDataType,
	issuer *x509.Certificate,
	want int,
) {
	t.Helper()

	result, err := contract.NewChecker(nil).Status(t.Context(), data)
	if err != nil {
		t.Fatalf("Status = %v; want nil", err)
	}

	der, err := base64.StdEncoding.DecodeString(result)
	if err != nil {
		t.Fatal(err)
	}

	response, err := ocsp.ParseResponse(der, issuer)
	if err != nil || response.Status != want ||
		response.IssuerHash != crypto.SHA256 {
		t.Errorf("response = %v, %v; want status %d", response, err, want)
	}
}

// Hash data that is not hexadecimal, and a responder that does not answer, are
// not verified (M06.FR.04).
func TestHashes_Failures(t *testing.T) {
	t.Parallel()

	closed := httptest.NewServer(http.NotFoundHandler())
	wrong := httptest.NewServer(http.NotFoundHandler())

	closed.Close()
	t.Cleanup(wrong.Close)

	const serial = "1"

	checker := contract.NewChecker(nil)

	for _, data := range []*types.OCSPRequestDataType{
		{IssuerNameHash: "x", SerialNumber: serial, ResponderUrl: wrong.URL},
		{SerialNumber: "", ResponderUrl: wrong.URL},
		{SerialNumber: serial, ResponderUrl: wrong.URL},
		{SerialNumber: serial, ResponderUrl: closed.URL},
		{SerialNumber: serial, ResponderUrl: "://"},
	} {
		_, statusErr := checker.Status(t.Context(), data)
		checkErr := checker.CheckHashes(
			t.Context(), []*types.OCSPRequestDataType{data},
		)

		if !errors.Is(statusErr, contract.ErrUnverified) ||
			!errors.Is(checkErr, contract.ErrUnverified) {
			t.Errorf("%v: %v, %v; want ErrUnverified",
				data, statusErr, checkErr)
		}
	}
}

// The number of contracts goes down by one with each request (M01.FR.07). A
// request of ISO 15118-2 has no such number (M01.FR.02).
func TestOffers(t *testing.T) {
	t.Parallel()

	offers := contract.NewOffers()
	chains := int32(10)

	exi, remaining := offers.Next(
		"CS001", new(messages.Get15118EVCertificateRequest),
	)
	if exi == "" || remaining != nil {
		t.Errorf("Next = %q, %v; want an answer without a number",
			exi, remaining)
	}

	for _, want := range []int32{2, 1, 0, 2} {
		_, remaining = offers.Next(
			"cs001", &messages.Get15118EVCertificateRequest{
				MaximumContractCertificateChains: &chains,
			},
		)
		if remaining == nil || *remaining != want {
			t.Errorf("remaining = %v; want %d", remaining, want)
		}
	}
}
