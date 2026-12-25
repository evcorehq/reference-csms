// Package ocpp21 serves the Decider of the reference CSMS to the engine, on
// the OCPP 2.1 Decider API of github.com/evcorehq/ocppapi.
//
// [Server] implements the DeciderService. The engine calls it for the
// business answers of the CSMS, and the Server gives them:
//
//   - BootNotification: the answer that the operator set for the station, or
//     Accepted (use cases B01 to B03).
//   - Authorize and TransactionEvent: idTokenInfo with the status and the
//     group of the idToken in the token table. An idToken the table does not
//     hold is Unknown. An idToken of type NoAuthorization (C02.FR.02) or
//     DirectPayment (C18.FR.05) is Accepted. A prepaid card without money is
//     NoCredit (C17.FR.02). A TransactionEvent without an idToken gets no
//     idTokenInfo.
//   - Authorize: the certificateStatus of a contract certificate (C07), and the
//     tariff (I08.FR.01) and the energy transfers (Q01.FR.01) of the driver.
//   - TransactionEvent: the transactionLimit when the CSMS sets one
//     (E16.FR.02), and the running or the final cost in totalCost, when it is
//     known (I02.FR.01 and I03.FR.02).
//   - NotifyEVChargingNeeds, NotifyEVChargingSchedule and
//     PullDynamicScheduleUpdate: from the charging profiles of the running
//     transactions (K15 to K20 and K28).
//   - OpenPeriodicEventStream: Accepted (N11.FR.03).
//   - VatNumberValidation: Accepted for a VAT number of the European Union
//     (C18.FR.09).
//   - NotifySettlement: the address of the receipt, when the CSMS gives it
//     (C21.FR.03).
//   - SignCertificate: Accepted when package renewal accepts the request
//     (A02.FR.11). Without a Certificate Authority, and for a
//     V2G20Certificate, Rejected (A02.FR.12).
//   - GetCertificateStatus: the OCSP response (M06.FR.03).
//   - Get15118EVCertificate: a contract for the EV (M01 and M02).
//   - DataTransfer: UnknownVendorId, because the reference CSMS implements no
//     vendor extension (P02.FR.06).
//
// Each answer needs its own part of [Services]. Without that part the Server
// gives the answer that promises nothing: Rejected, Failed or no value.
//
// When a store fails, the Server answers the call with the gRPC code
// Unavailable and never guesses a status. The engine then sends the fallback
// of ADR 0017.
package ocpp21
