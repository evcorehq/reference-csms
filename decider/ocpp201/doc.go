// Package ocpp201 serves the Decider of the reference CSMS to the engine, on
// the OCPP 2.0.1 Decider API of github.com/evcorehq/ocppapi.
//
// [Server] implements the DeciderService. The engine calls it for the
// business answers of the CSMS, and the Server gives them:
//
//   - BootNotification: the answer that the operator set for the station, or
//     Accepted (use cases B01 to B03).
//   - Authorize and TransactionEvent: idTokenInfo with the status and the
//     group of the idToken in the token table. An idToken the table does not
//     hold is Unknown. An idToken of type NoAuthorization is Accepted
//     (C02.FR.02). A TransactionEvent without an idToken gets no idTokenInfo.
//   - TransactionEvent with eventType Updated or Ended: the running or the
//     final cost in totalCost, when it is known (I02.FR.01 and I03.FR.02,
//     package cost).
//   - DataTransfer: UnknownVendorId, because the reference CSMS implements no
//     vendor extension (P02.FR.06).
//   - SignCertificate: Accepted when package renewal accepts the request
//     (A02.FR.11). Without a Certificate Authority, and for a V2GCertificate,
//     Rejected (A02.FR.12).
//
// When a store fails, the Server answers the call with the gRPC code
// Unavailable and never guesses a status. The engine then sends the fallback
// of ADR 0017.
package ocpp201
