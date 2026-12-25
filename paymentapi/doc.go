// Package paymentapi is the HTTP side of the ad hoc payments of package
// payment.
//
//	POST /stations/{id}/payments
//
// is the call of a stand-alone payment terminal that authorized a card (use
// case C24). The CSMS starts the transaction with RequestStartTransaction, and
// gives it the limit:
//
//	{"evseId": 1, "cardLast4Digits": "1234", "limit": {"maxCost": 50}}
//
// The answer is 200 with {"pspRef": "...", "status": "Authorized"}, and the
// status Canceled when the station does not start it. 400 is an invalid body.
//
//	GET /pay/{station}/{evse}/{totp}/{version}
//
// is the page behind the QR code of a station (C25). The URL template of the
// station is the public address with this path. The query can have maxenergy
// (Wh), maxtime (s) and maxcost. A URL with a wrong one-time password, or
// without one of its parts, gets a page that says that the QR code is not
// valid, and starts nothing. A valid one gets the page of a test payment
// service provider, where the driver authorizes the payment; that starts the
// transaction.
//
//	GET /receipts/{pspRef}
//
// is the receipt of a payment (C21.FR.03).
//
// No payment service provider is behind it, and no money moves. The API of the
// terminal has no authentication of its own.
package paymentapi
