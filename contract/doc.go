// Package contract serves the contracts of EV drivers for ISO 15118 (Plug &
// Charge) in the reference CSMS.
//
// [Checker] checks the contract certificate of an AuthorizeRequest (use case
// C07), and gets the status of a certificate for a station (M06). It asks the
// OCSP responder that the certificate, or the station, names.
//
// [Offers] answers the requests of an EV for a contract certificate (M01 and
// M02). A real CSMS passes them to a contract certificate pool. Offers has a
// fixed answer in place of one, which no EV can use: it is for tests of the
// message exchange.
package contract
