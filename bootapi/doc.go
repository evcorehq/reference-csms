// Package bootapi serves the answer that a station gets when it boots, over
// HTTP. The operator accepts, holds or refuses a station with it, in every
// OCPP version.
//
// There is one route:
//
//	GET /stations/{id}/boot-notification  200 with the answer
//	PUT /stations/{id}/boot-notification  200 with the answer it stored
//
// id is the station identity, percent-encoded. An answer is an object with the
// registration status, which is Accepted, Pending or Rejected, and the
// interval in seconds:
//
//	{"status": "Pending", "interval": 300}
//
// The answer holds for every BootNotification of the station until the next
// PUT. A station that the operator never set is Accepted. The station gets a
// new answer when it boots again: the CSMS can ask for that with
// TriggerMessage.
//
// A request the API refuses gets a JSON object with one member, error: 400 for
// an invalid status, interval or body, 405 for another method, 413 for a body
// over 64 KiB and 500 when the store fails.
//
// The API has no authentication and no TLS. Serve it only on a trusted
// network, such as a test rig or the host of a demo.
package bootapi
