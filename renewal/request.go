package renewal

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/evcorehq/ocppapi/admin"
)

// ErrRefused is returned by [Renewer.SignCertificate] for a Certificate Signing
// Request that the CSMS does not get signed.
var ErrRefused = errors.New("renewal: certificate signing request refused")

// requestBlock is the PEM type of a Certificate Signing Request (RFC 7468,
// section 7).
const requestBlock = "CERTIFICATE REQUEST"

// The smallest keys, in bits (A00.FR.502 and A00.FR.503).
const (
	minRSABits   = 2048
	minCurveBits = 224
)

// parseRequest reads the csr of a SignCertificate.req: one PKCS #10 request in
// PEM, signed with its own key, which is strong enough.
func parseRequest(csr string) (*x509.CertificateRequest, error) {
	block, rest := pem.Decode([]byte(csr))
	if block == nil || block.Type != requestBlock ||
		strings.TrimSpace(string(rest)) != "" {
		return nil, fmt.Errorf(
			"%w: not one %s in PEM", ErrRefused, requestBlock,
		)
	}

	request, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRefused, err)
	}

	err = request.CheckSignature()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRefused, err)
	}

	if !strongKey(request.PublicKey) {
		return nil, fmt.Errorf(
			"%w: the key is not RSA with %d bits or elliptic curve with %d",
			ErrRefused, minRSABits, minCurveBits,
		)
	}

	return request, nil
}

// strongKey says whether a public key has a kind and a length that the spec
// allows.
func strongKey(key any) bool {
	switch key := key.(type) {
	case *rsa.PublicKey:
		return key.N.BitLen() >= minRSABits
	case *ecdsa.PublicKey:
		return key.Curve.Params().BitSize >= minCurveBits
	default:
		return false
	}
}

// checkSubject compares the subject of request with the one that the engine
// has for the Charge Point. A nil subject refuses every request.
func checkSubject(
	request *x509.CertificateRequest,
	subject *admin.CertificateSubject,
) error {
	if subject == nil {
		return fmt.Errorf(
			"%w: the engine has no certificate subject for the station",
			ErrRefused,
		)
	}

	if request.Subject.CommonName != subject.GetSerialNumber() {
		return fmt.Errorf(
			"%w: the commonName is not the serial number of the station",
			ErrRefused,
		)
	}

	if !slices.Contains(
		request.Subject.Organization, subject.GetOrganizationName(),
	) {
		return fmt.Errorf(
			"%w: no organizationName is the organization of the station",
			ErrRefused,
		)
	}

	return nil
}
