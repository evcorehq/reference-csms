// Package contract serves the contracts of EV drivers for ISO 15118 (Plug &
// Charge) in the reference CSMS.
//
// [Checker] checks the contract certificate of an AuthorizeRequest (use case
// C07), and gets the status of a certificate for a station (M06). It asks the
// OCSP responder that the certificate, or the station, names.
//
// [Provider] passes the requests of an EV for a contract certificate (M01 and
// M02) to a contract certificate provider, and gives the EV its answers.
package contract
