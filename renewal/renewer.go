package renewal

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocppapi/admin"
	"google.golang.org/grpc"
)

// maxWaiting is how many accepted requests can wait for the Authority. The
// next one is refused (A02.FR.12).
const maxWaiting = 64

// errRejected reports a station that refused its new certificate
// (A02.FR.07).
var errRejected = errors.New("renewal: the station rejected the certificate")

// Stations gives what the engine knows about a station. The client of its
// Administration API is one.
type Stations interface {
	GetStation(
		ctx context.Context,
		request *admin.GetStationRequest,
		options ...grpc.CallOption,
	) (*admin.GetStationResponse, error)
}

// accepted is a request that waits for its signature.
type accepted struct {
	request   *x509.CertificateRequest
	requestID *int32
	stationID string
}

// Renewer renews the certificates of the stations of one OCPP version. Build it
// with [New]. It is safe for concurrent use.
type Renewer struct {
	authority *Authority
	stations  Stations
	send      Sender
	waiting   chan accepted
	usage     x509.ExtKeyUsage
}

// New returns a Renewer that has authority sign the requests, and sends the
// certificates with send: [OCPP16], [OCPP201] or [OCPP21].
func New(
	authority *Authority,
	stations Stations,
	send Sender,
) *Renewer {
	return &Renewer{
		authority: authority,
		stations:  stations,
		send:      send,
		waiting:   make(chan accepted, maxWaiting),
		usage:     x509.ExtKeyUsageClientAuth,
	}
}

// NewV2G returns a Renewer for the V2G certificates of the stations, which they
// show to an EV (ISO 15118). authority is a V2G root or one of its sub CAs. The
// Renewer does not check the subject of a request, because the engine does not
// have the one of a V2G certificate. Use the Sender [V2G201],
// [V2G21] or [V2G20For21].
func NewV2G(authority *Authority, send Sender) *Renewer {
	return &Renewer{
		authority: authority,
		stations:  nil,
		send:      send,
		waiting:   make(chan accepted, maxWaiting),
		usage:     x509.ExtKeyUsageServerAuth,
	}
}

// SignCertificate checks the csr of a SignCertificate.req and accepts it:
// [Renewer.Run] signs it and sends the certificate. An error means that the
// answer to the Charge Point is Rejected (A02.FR.12). It wraps [ErrRefused]
// when the request itself is at fault.
func (r *Renewer) SignCertificate(
	ctx context.Context,
	stationID string,
	csr string,
) error {
	return r.SignRequest(ctx, stationID, csr, nil)
}

// SignRequest is [Renewer.SignCertificate] for a request of OCPP 2.1 that has a
// requestId: the CertificateSignedRequest gets it too (A02.FR.25). A nil
// requestID means that the request has none.
func (r *Renewer) SignRequest(
	ctx context.Context,
	stationID string,
	csr string,
	requestID *int32,
) error {
	request, err := parseRequest(csr)
	if err != nil {
		return err
	}

	err = r.checkStation(ctx, stationID, request)
	if err != nil {
		return err
	}

	select {
	case r.waiting <- accepted{
		request: request, requestID: requestID, stationID: stationID,
	}:
		return nil
	default:
		return fmt.Errorf("%w: too many requests are waiting", ErrRefused)
	}
}

// Run signs the accepted requests and sends the certificates, one after the
// other, until ctx ends. It calls report after each one: with nil when the
// Charge Point accepted the certificate, and with the reason otherwise. Run
// does not try again: a Charge Point that gets no certificate sends a new
// request (A02.FR.17).
func (r *Renewer) Run(
	ctx context.Context,
	report func(stationID string, err error),
) {
	for {
		select {
		case <-ctx.Done():
			return
		case next := <-r.waiting:
			report(next.stationID, r.renew(ctx, next))
		}
	}
}

// checkStation compares the subject of request with the one that the engine has
// for the station.
func (r *Renewer) checkStation(
	ctx context.Context,
	stationID string,
	request *x509.CertificateRequest,
) error {
	if r.stations == nil {
		return nil
	}

	answer, err := r.stations.GetStation(
		ctx, &admin.GetStationRequest{StationId: stationID},
	)
	if err != nil {
		return fmt.Errorf("renewal: read station: %w", err)
	}

	return checkSubject(request, answer.GetStation().GetCertificateSubject())
}

// renew signs one request and sends the certificate.
func (r *Renewer) renew(ctx context.Context, next accepted) error {
	chain, err := r.authority.sign(next.request, r.usage, time.Now())
	if err != nil {
		return err
	}

	accepted, err := r.send(ctx, next.stationID, chain, next.requestID)
	if err != nil {
		return fmt.Errorf("renewal: send certificate: %w", err)
	}

	if !accepted {
		return errRejected
	}

	return nil
}
