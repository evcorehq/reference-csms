package renewal

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"time"
)

// Validity is how long a certificate of an [Authority] is valid, unless the
// certificate of the Authority ends before.
const Validity = 365 * 24 * time.Hour

// clockSkew is how far in the past a certificate starts, so that a Charge
// Point whose clock is a little behind accepts it (A02.FR.06).
const clockSkew = 5 * time.Minute

// certificateBlock is the PEM type of a certificate (RFC 7468, section 5).
const certificateBlock = "CERTIFICATE"

// ErrNotAuthority is returned by [LoadAuthority] when the certificate is not
// the one of a Certificate Authority.
var ErrNotAuthority = errors.New(
	"renewal: not the certificate of a certificate authority",
)

// Authority is a Certificate Authority that signs in this process, for tests
// and demos. Build it with [LoadAuthority]. It is safe for concurrent use.
type Authority struct {
	certificate *x509.Certificate
	key         crypto.PrivateKey
	algorithm   x509.SignatureAlgorithm
}

// LoadAuthority reads the certificate and the private key of the Authority
// from two PEM files. The key is an RSA or an ECDSA key.
func LoadAuthority(certFile, keyFile string) (*Authority, error) {
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("renewal: load authority: %w", err)
	}

	if !pair.Leaf.IsCA {
		return nil, fmt.Errorf("%w: %s", ErrNotAuthority, certFile)
	}

	// "For signing by the certificate authority RSA-PSS, or ECDSA SHOULD be
	// used", with SHA-256 (A00.FR.505 and A00.FR.506).
	var algorithm x509.SignatureAlgorithm

	switch pair.PrivateKey.(type) {
	case *rsa.PrivateKey:
		algorithm = x509.SHA256WithRSAPSS
	case *ecdsa.PrivateKey:
		algorithm = x509.ECDSAWithSHA256
	default:
		return nil, fmt.Errorf("%w: %s: the key is not RSA or ECDSA",
			ErrNotAuthority, keyFile)
	}

	return &Authority{
		certificate: pair.Leaf,
		key:         pair.PrivateKey,
		algorithm:   algorithm,
	}, nil
}

// Roots returns a pool with the certificate of the Authority, to verify the
// certificates below it.
func (a *Authority) Roots() *x509.CertPool {
	roots := x509.NewCertPool()
	roots.AddCert(a.certificate)

	return roots
}

// sign returns the certificate for the subject and the key of request, in PEM.
// The certificate of the Authority follows when it is not a root: "This can
// also contain the necessary sub CA certificates" (section 5.1).
func (a *Authority) sign(
	request *x509.CertificateRequest,
	usage x509.ExtKeyUsage,
	now time.Time,
) (string, error) {
	end := now.Add(Validity)
	if end.After(a.certificate.NotAfter) {
		end = a.certificate.NotAfter
	}

	//nolint:exhaustruct_v5 // CreateCertificate fills in the serial number
	template := &x509.Certificate{
		Subject:               request.Subject,
		NotBefore:             now.Add(-clockSkew),
		NotAfter:              end,
		SignatureAlgorithm:    a.algorithm,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{usage},
		BasicConstraintsValid: true,
	}

	der, err := x509.CreateCertificate(
		rand.Reader, template, a.certificate, request.PublicKey, a.key,
	)
	if err != nil {
		return "", fmt.Errorf("renewal: sign certificate: %w", err)
	}

	chain := encode(der)
	if !bytes.Equal(a.certificate.RawIssuer, a.certificate.RawSubject) {
		chain += encode(a.certificate.Raw)
	}

	return chain, nil
}

// encode returns a certificate in PEM (A00.FR.507).
func encode(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{
		Type:    certificateBlock,
		Headers: nil,
		Bytes:   der,
	}))
}
