# 0005. A test Certificate Authority for certificate renewal

- Status: Accepted
- Date: 2026-12-25

## Context

A Charge Point with security profile 3 renews its certificate: it sends a
Certificate Signing Request, and gets the signed certificate back (OCPP 1.6
Security Whitepaper, use cases A02 and A03). The engine signs nothing. It
passes the request to its CSMS through the Decider API, and the CSMS sends the
certificate through the Command API.

The spec says: "The Central System SHOULD NOT sign the certificate itself, but
instead forwards the CSR to a dedicated certificate authority server"
(A02.FR.04). The certification cases TC_074 and TC_077 need a signed
certificate.

## Decision

The reference CSMS holds a small Certificate Authority, in the package
`renewal`. It is for tests and demos. A real CSMS sends the request to a
dedicated Certificate Authority.

- The operator gives its certificate and private key as two PEM files. Without
  them the reference CSMS rejects every request (A02.FR.12).
- It signs only a request whose commonName and organizationName are the ones
  that the engine has for the station. The Administration API gives them.
- The answer to the request does not wait for the signature, as with a real
  authority. The certificate follows in its own message.
- It uses only the standard library.

## Consequences

- The certification cases run end to end without an outside service.
- The private key of the authority is on the disk of the CSMS. That is not safe
  for production, and the README and the package documentation say so.
- Accepted requests wait in memory. When the program stops, they are lost, and
  the Charge Point sends them again (A02.FR.17).
