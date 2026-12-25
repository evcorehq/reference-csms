package renewal

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/ocpp16/command"
	"google.golang.org/grpc"
)

// maxWaiting is how many accepted requests can wait for the Authority. The
// next one is refused (A02.FR.12).
const maxWaiting = 64

// errRejected reports a Charge Point that refused its new certificate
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

// Commands sends a signed certificate to a Charge Point. The client of the
// Command API of the engine is one.
type Commands interface {
	CertificateSigned(
		ctx context.Context,
		request *command.CertificateSignedRequest,
		options ...grpc.CallOption,
	) (*command.CertificateSignedResponse, error)
}

// accepted is a request that waits for its signature.
type accepted struct {
	request   *x509.CertificateRequest
	stationID string
}

// Renewer renews the certificates of Charge Points. Build it with [New]. It is
// safe for concurrent use.
type Renewer struct {
	authority *Authority
	stations  Stations
	commands  Commands
	waiting   chan accepted
}

// New returns a Renewer that has authority sign the requests.
func New(
	authority *Authority,
	stations Stations,
	commands Commands,
) *Renewer {
	return &Renewer{
		authority: authority,
		stations:  stations,
		commands:  commands,
		waiting:   make(chan accepted, maxWaiting),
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
	request, err := parseRequest(csr)
	if err != nil {
		return err
	}

	answer, err := r.stations.GetStation(
		ctx, &admin.GetStationRequest{StationId: stationID},
	)
	if err != nil {
		return fmt.Errorf("renewal: read station: %w", err)
	}

	err = checkSubject(request, answer.GetStation().GetCertificateSubject())
	if err != nil {
		return err
	}

	select {
	case r.waiting <- accepted{request: request, stationID: stationID}:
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

// renew signs one request and sends the certificate.
func (r *Renewer) renew(ctx context.Context, next accepted) error {
	chain, err := r.authority.sign(next.request, time.Now())
	if err != nil {
		return err
	}

	answer, err := r.commands.CertificateSigned(
		ctx, &command.CertificateSignedRequest{
			StationId:        next.stationID,
			CertificateChain: chain,
		},
	)
	if err != nil {
		return fmt.Errorf("renewal: send certificate: %w", err)
	}

	if answer.GetStatus() != signedAccepted {
		return errRejected
	}

	return nil
}

// signedAccepted is the status Accepted of CertificateSigned.conf.
const signedAccepted = command.
	CertificateSignedStatusEnumType_CERTIFICATE_SIGNED_STATUS_ENUM_TYPE_ACCEPTED
