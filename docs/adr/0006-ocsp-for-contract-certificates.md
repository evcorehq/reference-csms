# 0006. golang.org/x/crypto/ocsp checks contract certificates

- Status: Accepted
- Date: 2026-12-25

## Context

With Plug & Charge a driver authorizes with the contract certificate in the EV
(ISO 15118). The station sends its hash data, or the whole chain, in the
AuthorizeRequest. The CSMS checks with OCSP whether the certificate is valid
(OCPP 2.0.1 and 2.1, C07.FR.05). A station also asks the CSMS for the OCSP
response of its own certificate, in DER and base64 (M06.FR.03 and M06.FR.09).

OCSP is a binary protocol (RFC 6960, in ASN.1). The standard library of Go has
no OCSP.

## Decision

The package `contract` uses `golang.org/x/crypto/ocsp`. The Go team maintains
it, and the module was in the build already, through gRPC and pgx.

- `contract` sends each request over HTTP to the responder that the certificate
  or the hash data names.
- The roots that it trusts are the V2G Certificate Authority of the settings.
  Without one no contract certificate is valid.
- The request of an EV for a contract (M01 and M02) goes to the contract
  certificate provider of the settings. Without one the answer is Failed.

## Consequences

- We write no ASN.1 code of our own.
- The CSMS sends an HTTP request to an address that a station names. That is
  what the spec asks for. On a public network, limit where the program can
  connect to.
- The hash data does not hold the certificate of the issuer. The CSMS cannot
  verify the signature of a response that does not carry the certificate of its
  signer.
