// Package commandapi serves the operator commands of the reference CSMS
// over HTTP. An operator, or a test rig that plays the operator, asks the
// CSMS to send an OCPP operation to a station; the CSMS sends it through the
// Command API of the engine (packages
// github.com/evcorehq/ocppapi/ocpp16/command and
// github.com/evcorehq/ocppapi/ocpp201/command) and returns the station's
// answer.
//
// There is one route:
//
//	POST /stations/{id}/commands/{action}
//
// id is the identity of the station, percent-encoded. action is the name the
// spec gives the operation, one of those that the CSMS sends in the OCPP
// version of the station. The version is the one of its last connection, and
// the handler asks the engine for it (Administration API, GetStation).
//
//   - OCPP 1.6: the operations that the Central System initiates (chapter 5)
//     and those of the OCPP 1.6 Security Whitepaper.
//   - OCPP 2.0.1: the messages that the CSMS sends (Part 2, chapter Messages).
//
// The body is the JSON payload of the action's .req message, written as the
// spec writes it, and the answer is the payload of the .conf message that the
// station sent:
//
//	POST /stations/CP001/commands/Reset
//	{"type": "Soft"}
//
//	200 {"status": "Accepted"}
//
// A request the API refuses gets a JSON object with one member, error:
//
//	400  the body is no valid payload, or the engine finds that it breaks
//	     a rule of the spec; nothing was sent
//	404  no such station, no such action in its OCPP version, or no such
//	     route
//	405  a method the route does not have
//	413  a body over 64 KiB
//	502  the station answered with a CALLERROR, or the engine failed
//	503  the station is not connected, or the engine cannot be
//	     reached; nothing was sent
//	504  the station sent no answer in time; the operation may or may
//	     not have run
//
// The API has no authentication and no TLS. Serve it only on a trusted
// network, such as a test rig or the host of a demo: anyone who reaches it
// can send any command to any station.
package commandapi
