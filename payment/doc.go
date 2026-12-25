// Package payment handles the ad hoc payments of OCPP 2.1: the ones at a
// payment terminal of a station (use cases C18 to C22), at a stand-alone
// payment terminal (C24) and on the web page behind a QR code (C25).
//
// [Payments] starts a transaction for a payment, gives it its limit, and keeps
// the settlement for the receipt. [ValidateTOTP] checks the one-time password
// of a QR code, and [IsVATNumber] a VAT number.
//
// It is for tests and demos. No payment service provider is behind it, so no
// money moves: a payment is authorized as soon as someone asks for it. The
// payments live in memory and are gone when the program stops.
package payment
