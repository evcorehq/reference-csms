package ocpp201

import (
	"context"

	"github.com/evcorehq/ocppapi/ocpp201/messages"
	messages21 "github.com/evcorehq/ocppapi/ocpp21/messages"
	types21 "github.com/evcorehq/ocppapi/ocpp21/types"
)

// Costs gives the cost of a transaction. A cost.Calculator201 is one.
type Costs interface {
	// TotalCost returns the cost of the transaction up to event, as a
	// decimal: the running cost for Updated, the final cost for Ended. It
	// returns false when the cost is not known.
	TotalCost(
		ctx context.Context,
		stationID string,
		event *messages.TransactionEventRequest,
	) (string, bool)
}

// Signer gets the Certificate Signing Requests of the Charging Stations
// signed. A renewal.Renewer is one.
type Signer interface {
	// SignCertificate accepts the csr. An error rejects it.
	SignCertificate(ctx context.Context, stationID, csr string) error
}

// The services below work for the stations of OCPP 2.1 too, so they take the
// messages of that version. It has every field of the ones of OCPP 2.0.1.

// Sessions holds the running transactions. A charging.Sessions is one.
type Sessions interface {
	// Event201 records an event of a station of OCPP 2.0.1.
	Event201(stationID string, event *messages21.TransactionEventRequest)
	// Needs answers the charging needs of an EV.
	Needs(
		stationID string, request *messages21.NotifyEVChargingNeedsRequest,
	) types21.NotifyEVChargingNeedsStatusEnumType
	// Schedule reports whether the schedule of an EV is within its limits.
	Schedule(
		stationID string, request *messages21.NotifyEVChargingScheduleRequest,
	) bool
}

// Certificates checks contract certificates. A contract.Checker is one. The
// errors are those of package contract.
type Certificates interface {
	// CheckHashes checks the certificates that the station verified.
	CheckHashes(
		ctx context.Context, hashes []*types21.OCSPRequestDataType,
	) error
	// CheckChain checks a chain in PEM.
	CheckChain(ctx context.Context, chain, emaid string) error
	// Status returns the OCSP response for a certificate, in base64.
	Status(
		ctx context.Context, data *types21.OCSPRequestDataType,
	) (string, error)
}

// Contracts gives the contract certificates for an EV. A contract.Provider is
// one.
type Contracts interface {
	// Next returns the contract. OCPP 2.0.1 does not say how many remain.
	Next(
		ctx context.Context,
		stationID string,
		request *messages21.Get15118EVCertificateRequest,
	) (exiResponse string, remaining *int32, err error)
}
