package charging

import (
	"strings"
	"sync"

	"github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/grpc"
)

// maxWaiting is how many charging profiles can wait to be sent.
const maxWaiting = 64

// Sessions holds the running transactions of the stations of OCPP 2.0.1 and
// 2.1. Build it with [New]. It is safe for concurrent use.
//
// Its methods take the messages of OCPP 2.1, which have every field of the ones
// of OCPP 2.0.1. A station of OCPP 2.0.1 gets the commands of its own version.
//
// It is a connection to the engine: a command that goes through it reaches the
// engine unchanged, and Sessions remembers the charging profiles that the
// station accepts, and the limits that it supports.
type Sessions struct {
	engine   grpc.ClientConnInterface
	stations map[string]*station
	waiting  chan outgoing
	guard    sync.Mutex
}

var _ grpc.ClientConnInterface = (*Sessions)(nil)

// station is the state of one station.
type station struct {
	// limit waits for the next event of a transaction.
	limit *types.TransactionLimitType
	// payments holds the limit of each payment that waits for its
	// transaction, by idToken.
	payments map[string]*types.TransactionLimitType
	// transactions holds the running transactions, by transactionId.
	transactions map[string]*transaction
	// dynamic holds the values of the dynamic profiles, by profile id.
	dynamic map[int32]*types.ChargingScheduleUpdateType
	// supported holds the members of TxCtrlr.SupportedLimits, in lower case.
	// It is empty until the station reports them.
	supported map[string]bool
	// noProfiles says that the operator turned the charging profiles off.
	noProfiles bool
}

// transaction is the state of one running transaction.
type transaction struct {
	// profile is the last TxProfile that the station accepted, or that waits
	// to be sent.
	profile *command.SetChargingProfileRequest
	// modes holds the energy transfers that the driver may use. When it is
	// empty, each one that only charges is allowed.
	modes []types.EnergyTransferModeEnumType
	// evseID is the EVSE, or 0 when no event had one.
	evseID int32
	// hasCostLimit says that a limit in cost is active.
	hasCostLimit bool
	// is201 says that the station speaks OCPP 2.0.1.
	is201 bool
	// isPrepaid says that the limit of the prepaid card was sent.
	isPrepaid bool
}

// Driver is what the CSMS knows about the idToken of an event.
type Driver struct {
	// Balance is the balance of a prepaid card, as a decimal, or empty.
	Balance string
	// Modes holds the energy transfers that the driver may use, or none when
	// the CSMS has no list.
	Modes []types.EnergyTransferModeEnumType
}

// New returns a Sessions that sends its charging profiles through engine, a
// connection to the APIs of the engine.
func New(engine grpc.ClientConnInterface) *Sessions {
	return &Sessions{
		engine:   engine,
		stations: map[string]*station{},
		waiting:  make(chan outgoing, maxWaiting),
		guard:    sync.Mutex{},
	}
}

// Event records an event of a transaction, and returns the transactionLimit of
// its response, or nil. driver is nil when the event has no idToken or the
// idToken is not accepted. The second value says that the transaction has a
// limit in cost, so the response needs the totalCost (E16.FR.11).
func (s *Sessions) Event(
	stationID string,
	event *messages.TransactionEventRequest,
	driver *Driver,
) (*types.TransactionLimitType, bool) {
	s.guard.Lock()
	defer s.guard.Unlock()

	kept := s.station(stationID)
	transactionID := event.GetTransactionInfo().GetTransactionId()
	reported := event.GetTransactionInfo().GetTransactionLimit()

	running, isKnown := kept.transactions[transactionID]
	if !isKnown {
		running = new(transaction)
		kept.transactions[transactionID] = running
	}

	if event.GetEvse() != nil {
		kept.moveTo(event.GetEvse().GetId(), transactionID, running)
	}

	running.hasCostLimit = running.hasCostLimit ||
		reported.GetMaxCost() != ""

	if event.GetEventType() == ended {
		delete(kept.transactions, transactionID)

		return nil, running.hasCostLimit
	}

	if event.GetTriggerReason() == resumed {
		s.sendLater(running)
	}

	limit := below(
		kept.onlySupported(kept.nextLimit(running, event, driver)), reported,
	)
	running.hasCostLimit = running.hasCostLimit || limit.GetMaxCost() != ""

	return limit, running.hasCostLimit
}

// Event201 is [Sessions.Event] for a station of OCPP 2.0.1, which has no
// transactionLimit. From then on the charging profiles of the transaction go
// out in that version.
func (s *Sessions) Event201(
	stationID string,
	event *messages.TransactionEventRequest,
) {
	_, _ = s.Event(stationID, event, nil)

	s.guard.Lock()
	defer s.guard.Unlock()

	running, isRunning := s.station(stationID).
		transactions[event.GetTransactionInfo().GetTransactionId()]
	if isRunning {
		running.is201 = true
	}
}

// station returns the state of a station. The caller holds the guard. The
// identity is case insensitive (Part 4, section 3.1.1).
func (s *Sessions) station(stationID string) *station {
	key := strings.ToLower(stationID)

	kept, isKnown := s.stations[key]
	if !isKnown {
		kept = &station{
			limit:        nil,
			payments:     map[string]*types.TransactionLimitType{},
			transactions: map[string]*transaction{},
			dynamic:      map[int32]*types.ChargingScheduleUpdateType{},
			supported:    map[string]bool{},
			noProfiles:   false,
		}
		s.stations[key] = kept
	}

	return kept
}

// moveTo sets the EVSE of a transaction. An EVSE has one transaction at a time,
// so an earlier one there ended without an event for the CSMS.
func (s *station) moveTo(
	evseID int32,
	transactionID string,
	running *transaction,
) {
	running.evseID = evseID

	for otherID, other := range s.transactions {
		if other.evseID == evseID && otherID != transactionID {
			delete(s.transactions, otherID)
		}
	}
}
