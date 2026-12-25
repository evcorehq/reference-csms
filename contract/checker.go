package contract

import (
	"bytes"
	"context"
	"crypto"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/evcorehq/ocppapi/ocpp21/types"
	"golang.org/x/crypto/ocsp"
)

const (
	// responderTimeout is the time that an OCSP responder has.
	responderTimeout = 5 * time.Second
	// maxResponseBytes is the largest OCSP response that the Checker reads.
	maxResponseBytes = 64 << 10
	// hexBase is the base of a serial number.
	hexBase = 16
	// first is the place of the contract certificate in a chain, and of the
	// first entry in any other list.
	first = 0
	// issuers is the place of the first issuer in a chain.
	issuers = 1
	// equal is the result of Cmp for the same number.
	equal = 0
	// none is the length of a chain without certificates.
	none = 0
)

// The faults of a contract certificate.
var (
	// ErrExpired: a certificate of the chain has expired (C07.FR.15).
	ErrExpired = errors.New("contract: certificate expired")
	// ErrRevoked: a certificate of the chain is revoked (C07.FR.16).
	ErrRevoked = errors.New("contract: certificate revoked")
	// ErrUnverified: the chain is not valid, or nobody can say whether it is
	// (C07.FR.17).
	ErrUnverified = errors.New("contract: certificate not verified")
)

// Checker checks certificates. Build it with [NewChecker]. It is safe for
// concurrent use.
type Checker struct {
	roots  *x509.CertPool
	client *http.Client
}

// NewChecker returns a Checker that trusts the chains below roots: the V2G and
// MO root certificates. With nil roots no chain is valid.
func NewChecker(roots *x509.CertPool) *Checker {
	if roots == nil {
		roots = x509.NewCertPool()
	}

	return &Checker{
		roots: roots,
		//nolint:exhaustruct_v5 // the zero values are the defaults of http
		client: &http.Client{Timeout: responderTimeout},
	}
}

// CheckHashes checks the certificates of iso15118CertificateHashData, which the
// station verified, with their OCSP responders (C07.FR.05). It returns
// [ErrRevoked] or [ErrUnverified].
//
// The hash data does not have the issuer, so the Checker cannot verify the
// signature of a response that does not carry the certificate of its signer.
func (c *Checker) CheckHashes(
	ctx context.Context,
	hashes []*types.OCSPRequestDataType,
) error {
	for _, data := range hashes {
		request, err := requestFor(data)
		if err != nil {
			return err
		}

		_, err = c.ask(ctx, data.GetResponderUrl(), request, nil)
		if err != nil {
			return err
		}
	}

	return nil
}

// CheckChain checks a contract certificate and its chain, in PEM: the chain
// ends at one of the roots, and no certificate has expired or is revoked. When
// emaid is not empty it is the commonName of the contract certificate. It
// returns [ErrExpired], [ErrRevoked] or [ErrUnverified].
func (c *Checker) CheckChain(
	ctx context.Context,
	chain, emaid string,
) error {
	certificates, err := parseChain(chain)
	if err != nil {
		return err
	}

	leaf := certificates[first]
	if emaid != "" && plain(leaf.Subject.CommonName) != plain(emaid) {
		return fmt.Errorf("%w: another eMAID", ErrUnverified)
	}

	verified, err := c.verify(certificates)
	if err != nil {
		return err
	}

	if leaf.OCSPServer == nil {
		return fmt.Errorf("%w: no OCSP responder", ErrUnverified)
	}

	return c.checkStatuses(ctx, verified)
}

// Status returns the OCSP response for the certificate that data describes, in
// DER and then base64 (M06.FR.03 and M06.FR.09). The response can say that the
// certificate is revoked: that is a status too.
func (c *Checker) Status(
	ctx context.Context,
	data *types.OCSPRequestDataType,
) (string, error) {
	request, err := requestFor(data)
	if err != nil {
		return "", err
	}

	response, err := c.ask(ctx, data.GetResponderUrl(), request, nil)
	if response == nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(response), nil
}

// parseChain reads the certificates of a chain in PEM: the contract certificate
// and then its sub CAs.
func parseChain(chain string) ([]*x509.Certificate, error) {
	certificates := []*x509.Certificate{}

	for block, rest := pem.Decode([]byte(chain)); block != nil; block,
		rest = pem.Decode(rest) {
		certificate, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, unverified(err)
		}

		certificates = append(certificates, certificate)
	}

	if len(certificates) == none {
		return nil, fmt.Errorf("%w: no certificate in PEM", ErrUnverified)
	}

	return certificates, nil
}

// verify returns the chain from the first certificate to a root.
func (c *Checker) verify(
	certificates []*x509.Certificate,
) ([]*x509.Certificate, error) {
	between := x509.NewCertPool()
	for _, certificate := range certificates[issuers:] {
		between.AddCert(certificate)
	}

	//nolint:exhaustruct_v5 // the zero values are the defaults of x509
	chains, err := certificates[first].Verify(x509.VerifyOptions{
		Intermediates: between,
		Roots:         c.roots,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})

	fault, isInvalid := errors.AsType[x509.CertificateInvalidError](err)
	if isInvalid && fault.Reason == x509.Expired {
		return nil, fmt.Errorf("%w: %w", ErrExpired, err)
	}

	if err != nil {
		return nil, unverified(err)
	}

	// Each chain that Verify finds is good.
	return chains[first], nil
}

// checkStatuses asks the responder of each certificate of a chain that ends at
// a root. No responder vouches for the root.
func (c *Checker) checkStatuses(
	ctx context.Context, chain []*x509.Certificate,
) error {
	certificate := chain[first]

	for _, issuer := range chain[issuers:] {
		err := c.checkCertificate(ctx, certificate, issuer)
		if err != nil {
			return err
		}

		certificate = issuer
	}

	return nil
}

// checkCertificate asks the responder of a certificate. A sub CA without one is
// valid.
func (c *Checker) checkCertificate(
	ctx context.Context,
	certificate, issuer *x509.Certificate,
) error {
	if certificate.OCSPServer == nil {
		return nil
	}

	encoded, err := ocsp.CreateRequest(
		certificate, issuer, &ocsp.RequestOptions{Hash: crypto.SHA256},
	)
	if err != nil {
		return unverified(err)
	}

	request, err := ocsp.ParseRequest(encoded)
	if err != nil {
		return unverified(err)
	}

	_, err = c.ask(ctx, certificate.OCSPServer[first], request, issuer)

	return err
}

// requestFor returns the OCSP request for the hash data of a station.
func requestFor(data *types.OCSPRequestDataType) (*ocsp.Request, error) {
	name, nameErr := hex.DecodeString(data.GetIssuerNameHash())
	key, keyErr := hex.DecodeString(data.GetIssuerKeyHash())
	serial, isNumber := new(big.Int).SetString(
		data.GetSerialNumber(), hexBase,
	)

	if nameErr != nil || keyErr != nil || !isNumber {
		return nil, fmt.Errorf("%w: the hash data is not hexadecimal",
			ErrUnverified)
	}

	return &ocsp.Request{
		HashAlgorithm:  hashOf(data.GetHashAlgorithm()),
		IssuerNameHash: name,
		IssuerKeyHash:  key,
		SerialNumber:   serial,
	}, nil
}

// hashOf returns the hash function of the hash data.
func hashOf(algorithm types.HashAlgorithmEnumType) crypto.Hash {
	//nolint:exhaustive // every other one takes the default: SHA256
	switch algorithm {
	case types.HashAlgorithmEnumType_HASH_ALGORITHM_ENUM_TYPE_SHA384:
		return crypto.SHA384
	case types.HashAlgorithmEnumType_HASH_ALGORITHM_ENUM_TYPE_SHA512:
		return crypto.SHA512
	default:
		return crypto.SHA256
	}
}

// ask sends request to an OCSP responder. It returns the response in DER when
// there is a good one, together with [ErrRevoked] or [ErrUnverified] when the
// certificate is not good.
func (c *Checker) ask(
	ctx context.Context,
	responder string,
	request *ocsp.Request,
	issuer *x509.Certificate,
) ([]byte, error) {
	encoded, err := request.Marshal()
	if err != nil {
		return nil, unverified(err)
	}

	body, err := c.post(ctx, responder, encoded)
	if err != nil {
		return nil, fmt.Errorf("%w: OCSP responder: %w", ErrUnverified, err)
	}

	response, err := parseResponse(body, issuer)
	if err != nil {
		return nil, unverified(err)
	}

	isOld := !response.NextUpdate.IsZero() &&
		response.NextUpdate.Before(time.Now())
	isOther := response.SerialNumber.Cmp(request.SerialNumber) != equal

	if isOld || isOther {
		return nil, fmt.Errorf("%w: the OCSP response is not for this request",
			ErrUnverified)
	}

	switch response.Status {
	case ocsp.Good:
		return body, nil
	case ocsp.Revoked:
		return body, ErrRevoked
	default:
		return body, fmt.Errorf("%w: unknown to the OCSP responder",
			ErrUnverified)
	}
}

// parseResponse reads an OCSP response and checks its signature. The signer is
// issuer, or a responder with a certificate from issuer (RFC 6960, section
// 4.2.2.2). An issuer can put its own certificate in the response, and only a
// root signs its own one.
//
//nolint:wrapcheck // the caller wraps each error
func parseResponse(
	body []byte, issuer *x509.Certificate,
) (*ocsp.Response, error) {
	response, err := ocsp.ParseResponse(body, nil)
	if err != nil || issuer == nil || issuer.Equal(response.Certificate) {
		return response, err
	}

	return ocsp.ParseResponse(body, issuer)
}

// post sends an OCSP request over HTTP (RFC 6960, appendix A).
//
//nolint:wrapcheck // the caller wraps each error
func (c *Checker) post(
	ctx context.Context,
	responder string,
	encoded []byte,
) ([]byte, error) {
	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, responder, bytes.NewReader(encoded),
	)
	if err != nil {
		return nil, err
	}

	request.Header.Set("Content-Type", "application/ocsp-request")

	response, err := c.client.Do(request)
	if err != nil {
		return nil, err
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}

	return body, nil
}

// plain returns an eMAID without its optional separators, in upper case.
func plain(emaid string) string {
	return strings.ToUpper(strings.ReplaceAll(emaid, "-", ""))
}

// unverified returns err as an [ErrUnverified].
func unverified(err error) error {
	return fmt.Errorf("%w: %w", ErrUnverified, err)
}
