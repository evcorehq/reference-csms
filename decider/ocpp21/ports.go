package ocpp21

import (
	"context"

	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/charging"
)

// Sessions holds the running transactions. A charging.Sessions is one.
type Sessions interface {
	// Event records an event, and returns the limit for its response and
	// whether the transaction has a limit in cost.
	Event(
		stationID string,
		event *messages.TransactionEventRequest,
		driver *charging.Driver,
	) (*types.TransactionLimitType, bool)
	// Needs answers the charging needs of an EV.
	Needs(
		stationID string, request *messages.NotifyEVChargingNeedsRequest,
	) types.NotifyEVChargingNeedsStatusEnumType
	// Schedule reports whether the schedule of an EV is within its limits.
	Schedule(
		stationID string, request *messages.NotifyEVChargingScheduleRequest,
	) bool
	// Dynamic returns the values of a dynamic charging profile.
	Dynamic(
		stationID string, profileID int32,
	) (*types.ChargingScheduleUpdateType, bool)
}

// Payments holds the ad hoc payments. A payment.Payments is one.
type Payments interface {
	// End settles the payment of a transaction that ended.
	End(event *messages.TransactionEventRequest, totalCost string)
	// Notify keeps the settlement of a station, and reports whether the CSMS
	// gives the receipt.
	Notify(request *messages.NotifySettlementRequest) bool
	// ReceiptURL returns the address of a receipt, or "" when the CSMS has no
	// public address.
	ReceiptURL(reference string) string
}

// Certificates checks contract certificates. A contract.Checker is one. The
// errors are those of package contract.
type Certificates interface {
	// CheckHashes checks the certificates that the station verified.
	CheckHashes(ctx context.Context, hashes []*types.OCSPRequestDataType) error
	// CheckChain checks a chain in PEM.
	CheckChain(ctx context.Context, chain, emaid string) error
	// Status returns the OCSP response for a certificate, in base64.
	Status(
		ctx context.Context, data *types.OCSPRequestDataType,
	) (string, error)
}

// Contracts gives the contract certificates for an EV. A contract.Provider is
// one.
type Contracts interface {
	// Next returns the next contract, and how many remain.
	Next(
		ctx context.Context,
		stationID string,
		request *messages.Get15118EVCertificateRequest,
	) (exiResponse string, remaining *int32, err error)
}
