package fleet

import (
	"maps"
	"slices"
	"time"

	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
)

// maxHistory is the number of status changes a connector keeps.
const maxHistory = 512

// Station is what one Charge Point reported. A caller reads it and does not
// change it.
type Station struct {
	// ID is the Charge Point identity (OCPP-J 1.6, section 3.1.1).
	ID string
	// Connected tells whether the WebSocket connection is open.
	Connected bool
	// ConnectionAt is when Connected last changed.
	ConnectionAt time.Time
	// Subprotocol is the one agreed in the last handshake.
	Subprotocol string
	// Closed is how the last connection closed; nil while none did.
	Closed *events.Disconnected
	// Boot is the last BootNotification; nil before the first one.
	Boot *events.BootNotification
	// BootedAt is when the engine received Boot.
	BootedAt time.Time
	// LastEventAt is when the engine received the last event.
	LastEventAt time.Time

	connectors map[int32]*Connector
}

// Connector is what a Charge Point reported about one connector. Connector
// 0 is the main controller of the Charge Point.
type Connector struct {
	// ID is the connectorId.
	ID int32
	// Status is the last StatusNotification; nil before the first one.
	Status *events.StatusNotification
	// History holds the status changes, oldest first.
	History []StatusChange
	// Transaction is the open transaction; nil when there is none.
	Transaction *Transaction

	series map[Quantity][]Sample
}

// StatusChange is the moment a connector took a status.
type StatusChange struct {
	At     time.Time
	Status types.ChargePointStatus
}

// Transaction is an open transaction.
type Transaction struct {
	// ID is the transactionId that the engine issued.
	ID int32
	// Start is the StartTransaction that opened it.
	Start *events.StartTransaction
}

// newStation returns a Charge Point that reported nothing yet.
func newStation(stationID string) *Station {
	return &Station{
		ID:           stationID,
		Connected:    false,
		ConnectionAt: time.Time{},
		Subprotocol:  "",
		Closed:       nil,
		Boot:         nil,
		BootedAt:     time.Time{},
		LastEventAt:  time.Time{},
		connectors:   map[int32]*Connector{},
	}
}

// Connectors returns the connectors of the Charge Point, ordered by their
// id. Connector 0, the main controller, is among them when the Charge Point
// reported on it.
func (s *Station) Connectors() []*Connector {
	ids := slices.Sorted(maps.Keys(s.connectors))
	connectors := make([]*Connector, len(ids))

	for index, id := range ids {
		connectors[index] = s.connectors[id]
	}

	return connectors
}

// Connector returns the connector with the given id, and whether the
// Charge Point reported on it.
func (s *Station) Connector(connectorID int32) (*Connector, bool) {
	connector, known := s.connectors[connectorID]

	return connector, known
}

// Power returns the active power of the open transactions, in W. It is 0
// while the Charge Point is not connected, because no value is current.
func (s *Station) Power() float64 {
	var total float64

	if !s.Connected {
		return total
	}

	for _, connector := range s.connectors {
		power, _ := connector.Power()
		total += power
	}

	return total
}

// apply changes the state with an event that the engine received at the
// given time.
func (s *Station) apply(event *events.Event, receivedAt time.Time) {
	s.LastEventAt = receivedAt
	closed := event.GetDisconnected()

	// Any other event proves that the connection is open, also when the
	// first events of the stream are gone.
	if connected := closed == nil; connected != s.Connected {
		s.Connected = connected
		s.ConnectionAt = receivedAt
	}

	switch body := event.GetBody().(type) {
	case *events.Event_Connected:
		s.Subprotocol = body.Connected.GetSubprotocol()
		s.ConnectionAt = receivedAt
	case *events.Event_Disconnected:
		s.Closed = closed
	case *events.Event_BootNotification:
		s.Boot = body.BootNotification
		s.BootedAt = receivedAt
	case *events.Event_StatusNotification:
		s.status(body.StatusNotification, receivedAt)
	case *events.Event_StartTransaction:
		s.start(body.StartTransaction)
	case *events.Event_MeterValues:
		connector := s.ensureConnector(body.MeterValues.GetConnectorId())
		connector.record(body.MeterValues.GetMeterValue())
	case *events.Event_StopTransaction:
		s.stop(body.StopTransaction)
	default:
		// DataTransfer, and any event a later API adds, changes no state.
	}
}

// ensureConnector returns the connector with the given id, and adds it when
// it is new.
func (s *Station) ensureConnector(connectorID int32) *Connector {
	connector, known := s.connectors[connectorID]
	if !known {
		connector = &Connector{
			ID:          connectorID,
			Status:      nil,
			History:     nil,
			Transaction: nil,
			series:      map[Quantity][]Sample{},
		}
		s.connectors[connectorID] = connector
	}

	return connector
}

// status applies a StatusNotification. Its time is the timestamp of the
// Charge Point or, without one, the time of receipt (OCPP 1.6, section
// 6.47).
func (s *Station) status(
	notification *events.StatusNotification,
	receivedAt time.Time,
) {
	connector := s.ensureConnector(notification.GetConnectorId())
	changed := connector.Status == nil ||
		connector.Status.GetStatus() != notification.GetStatus()
	connector.Status = notification

	if !changed {
		return
	}

	changedAt := receivedAt
	if notification.GetTimestamp() != nil {
		changedAt = notification.GetTimestamp().AsTime()
	}

	connector.History = appendBounded(
		connector.History,
		StatusChange{At: changedAt, Status: notification.GetStatus()},
		maxHistory,
	)
}

// start opens a transaction. A connector has one transaction at a time, so
// a new one replaces a transaction whose StopTransaction never came.
func (s *Station) start(start *events.StartTransaction) {
	s.ensureConnector(start.GetConnectorId()).Transaction = &Transaction{
		ID:    start.GetTransactionId(),
		Start: start,
	}
}

// stop closes a transaction. StopTransaction names no connector, only the
// transaction (OCPP 1.6, section 6.49).
func (s *Station) stop(stop *events.StopTransaction) {
	for _, connector := range s.connectors {
		open := connector.Transaction
		if open == nil || open.ID != stop.GetTransactionId() {
			continue
		}

		connector.record(stop.GetTransactionData())
		connector.Transaction = nil
	}
}

// clone returns a copy that shares no changing state with s. The events
// themselves never change, so both hold the same ones.
func (s *Station) clone() *Station {
	copied := *s
	copied.connectors = make(map[int32]*Connector, len(s.connectors))

	for id, connector := range s.connectors {
		copied.connectors[id] = connector.clone()
	}

	return &copied
}

// clone returns a copy that shares no changing state with c.
func (c *Connector) clone() *Connector {
	copied := *c
	copied.History = slices.Clone(c.History)
	copied.series = make(map[Quantity][]Sample, len(c.series))

	for quantity, samples := range c.series {
		copied.series[quantity] = slices.Clone(samples)
	}

	return &copied
}
