// Package commandapi serves the operator commands of the reference CSMS
// over HTTP. An operator, or a test rig that plays the operator, asks the
// CSMS to send an OCPP 1.6 operation to a Charge Point; the CSMS sends it
// through the Command API of the engine (package
// github.com/evcorehq/ocppapi/ocpp16/command) and returns the Charge
// Point's answer.
//
// There is one route:
//
//	POST /stations/{id}/commands/{action}
//
// id is the Charge Point identity, percent-encoded. action is the name the
// spec gives the operation, one of those that the Central System sends (OCPP
// 1.6 chapter 5): CancelReservation, ChangeAvailability,
// ChangeConfiguration, ClearCache, ClearChargingProfile, DataTransfer,
// GetCompositeSchedule, GetConfiguration, GetDiagnostics,
// GetLocalListVersion, RemoteStartTransaction, RemoteStopTransaction,
// ReserveNow, Reset, SendLocalList, SetChargingProfile, TriggerMessage,
// UnlockConnector and UpdateFirmware. It can also be one of the OCPP 1.6
// Security Whitepaper: CertificateSigned, DeleteCertificate,
// ExtendedTriggerMessage, GetInstalledCertificateIds, GetLog,
// InstallCertificate and SignedUpdateFirmware.
//
// The body is the JSON payload of the action's .req message, written as the
// spec writes it, and the answer is the payload of the .conf message that the
// Charge Point sent:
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
//	404  no such action, or no such route
//	405  a method the route does not have
//	413  a body over 64 KiB
//	502  the Charge Point answered with a CALLERROR, or the engine failed
//	503  the Charge Point is not connected, or the engine cannot be
//	     reached; nothing was sent
//	504  the Charge Point sent no answer in time; the operation may or may
//	     not have run
//
// The API has no authentication and no TLS. Serve it only on a trusted
// network, such as a test rig or the host of a demo: anyone who reaches it
// can send any command to any Charge Point.
package commandapi
