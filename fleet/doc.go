// Package fleet rebuilds the state of the Charge Points from the events of
// the engine's OCPP 1.6 Events API (github.com/evcorehq/ocppapi).
//
// [Fleet] is the state: which Charge Points are connected, the status of
// each connector, the open transactions and the latest meter values. Apply
// changes it with one event. It keeps what the Charge Points reported, and
// it applies no OCPP rule: that is the engine's work.
//
// [Log] keeps the events with the state they lead to. It drops an event
// that arrives twice, because the Events API delivers at least once. It can
// also rebuild the state at an earlier event, so a program can show the
// past.
//
// Both hold a limited number of samples, status changes and events, so a
// program can run for a long time. Nothing is stored: after a restart, the
// program reads the events again.
//
// Heartbeat and Authorize are not events, so they do not show here.
package fleet
