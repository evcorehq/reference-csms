// Package ocpp16 serves the Decider of the reference CSMS to the engine, on
// the OCPP 1.6 Decider API of github.com/evcorehq/ocppapi.
//
// [Server] implements the DeciderService. The engine calls it for the
// business answers of the Central System, and the Server gives them:
//
//   - BootNotification: the answer that the operator set for the Charge
//     Point, or Accepted with a heartbeat interval of 60 seconds (package
//     boot). The engine calls the Decider only for a Charge Point it already
//     admitted by its identity (ADR 0016 in evcorehq/ocpp).
//   - Authorize, StartTransaction and StopTransaction: idTagInfo with the
//     status and the parentIdTag of the idTag in the token table. An idTag
//     the table does not hold is Invalid: OCPP 1.6 has no status Unknown
//     (section 7.2).
//   - DataTransfer: UnknownVendorId, because the reference CSMS implements
//     no vendor extension (section 4.3).
//   - SignCertificate: Accepted when the [Signer] accepts the request, and
//     Rejected otherwise or without a Signer (OCPP 1.6 Security Whitepaper,
//     use cases A02 and A03).
//
// When a store fails, the Server answers the call with the gRPC
// code Unavailable and never guesses a status. The engine then sends the
// fallback of ADR 0017: CALLERROR InternalError, and the Charge Point
// retries its transaction messages (section 3.7.1).
package ocpp16
