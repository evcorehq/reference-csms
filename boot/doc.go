// Package boot keeps the answer that the operator wants a station to get when
// it boots: the registration status and the interval of the
// BootNotification response, in every OCPP version.
//
// A station without an answer of its own is Accepted with the [Default]
// interval. The engine asks the CSMS only about a station that it knows, so the
// CSMS needs no list of its stations.
//
// An operator sets Pending to hold a station while its configuration is
// checked or changed, and Rejected to refuse it (OCPP 1.6 section 4.2; OCPP
// 2.0.1 Part 2, use cases B02 and B03).
package boot
