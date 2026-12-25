// Package renewal renews the certificates of stations: it answers the
// Certificate Signing Requests that they send, and has a Certificate
// Authority of its own sign them (OCPP 1.6 Security Whitepaper, and OCPP
// 2.0.1 and 2.1 Part 2, use cases A02 and A03).
//
// The versions have the same rules. A [Renewer] serves the stations of one
// version, and its [Sender] sends the CertificateSigned of that version. The
// text below uses the words of OCPP 1.6.
//
// A renewal has four steps:
//
//  1. An operator sends ExtendedTriggerMessage with SignChargePointCertificate
//     to the Charge Point (package commandapi), or the Charge Point finds that
//     its certificate ends soon. In OCPP 2.0.1 and 2.1 the operator
//     sends TriggerMessage with SignChargingStationCertificate.
//  2. The Charge Point sends SignCertificate, and the engine asks this CSMS.
//     [Renewer.SignCertificate] checks the request and accepts it.
//  3. [Renewer.Run] signs the request with the [Authority], and sends the
//     certificate with CertificateSigned through the engine's Command API.
//  4. The Charge Point connects again with the new certificate.
//
// The answer of step 2 does not wait for the signature: a real Certificate
// Authority can take minutes.
//
// # Checks
//
// "The applicable Certification Authority SHALL check the information in the
// CSR" (use case A02, remarks). The request is refused unless:
//
//   - it is one PEM block that holds a PKCS #10 request, signed with its own
//     key;
//   - its key has at least 2048 bits (RSA, A00.FR.502) or 224 bits (elliptic
//     curve, A00.FR.503);
//   - its commonName is the serial number of the Charge Point, and an
//     organizationName is the one that the engine has for it (A00.FR.511 and
//     A00.FR.509). The Administration API of the engine gives both.
//
// # A Certificate Authority for tests
//
// [Authority] reads its private key from a file and signs in this process. The
// spec asks for more: "The Central System SHOULD NOT sign the certificate
// itself, but instead forwards the CSR to a dedicated certificate authority
// server" (A02.FR.04). Use it for tests and demos only.
package renewal
