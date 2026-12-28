# renewal

```go
import "github.com/evcorehq/reference-csms/renewal"
```

Package renewal renews the certificates of stations: it answers the Certificate
Signing Requests that they send, and has a Certificate Authority of its own sign
them (OCPP 1.6 Security Whitepaper, and OCPP 2.0.1 and 2.1 Part 2, use cases A02
and A03).

The versions have the same rules. A [Renewer] serves the stations of one
version, and its [Sender] sends the CertificateSigned of that version. The text
below uses the words of OCPP 1.6.

A renewal has four steps:

1. An operator sends ExtendedTriggerMessage with SignChargePointCertificate to
   the Charge Point (package commandapi), or the Charge Point finds that its
   certificate ends soon. In OCPP 2.0.1 and 2.1 the operator sends
   TriggerMessage with SignChargingStationCertificate.
2. The Charge Point sends SignCertificate, and the engine asks this CSMS.
   [Renewer.SignCertificate] checks the request and accepts it.
3. [Renewer.Run] signs the request with the [Authority], and sends the
   certificate with CertificateSigned through the engine's Command API.
4. The Charge Point connects again with the new certificate.

The answer of step 2 does not wait for the signature: a real Certificate
Authority can take minutes.

The package reference also explains:

- [Checks](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#hdr-Checks)
- [A Certificate Authority for tests](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#hdr-A_Certificate_Authority_for_tests)

## Reference

| Name | What it is |
| --- | --- |
| [`Authority`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Authority) |  |
| [`LoadAuthority`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#LoadAuthority) | LoadAuthority reads the certificate and the private key of the Authority from two PEM files. |
| [`Commands16`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Commands16) | Commands16 sends a signed certificate to a Charge Point. |
| [`Commands201`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Commands201) | Commands201 sends a signed certificate to a Charging Station. |
| [`Commands21`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Commands21) | Commands21 sends a signed certificate to a Charging Station. |
| [`Renewer`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Renewer) | Renewer renews the certificates of the stations of one OCPP version. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#New) | New returns a Renewer that has authority sign the requests, and sends the certificates with send: OCPP16, OCPP201 or OCPP21. |
| [`NewV2G`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#NewV2G) | NewV2G returns a Renewer for the V2G certificates of the stations, which they show to an EV (ISO 15118). |
| [`Sender`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Sender) | Sender sends a certificate chain to a station with CertificateSigned, and says whether the station accepted it. |
| [`OCPP16`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#OCPP16) | OCPP16 returns the Sender for the Charge Points of OCPP 1.6. |
| [`OCPP201`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#OCPP201) | OCPP201 returns the Sender for the Charging Stations of OCPP 2.0.1. |
| [`OCPP21`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#OCPP21) | OCPP21 returns the Sender for the Charging Stations of OCPP 2.1. |
| [`V2G201`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#V2G201) | V2G201 is OCPP201 for the V2G certificates of the Charging Stations. |
| [`V2G20For21`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#V2G20For21) | V2G20For21 is V2G21 for the V2G certificates of ISO 15118-20. |
| [`V2G21`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#V2G21) | V2G21 is OCPP21 for the V2G certificates of the Charging Stations. |
| [`Stations`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Stations) | Stations gives what the engine knows about a station. |
| [`Validity`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Validity) | Validity is how long a certificate of an Authority is valid, unless the certificate of the Authority ends before. |
| [`ErrNotAuthority`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#ErrNotAuthority) | ErrNotAuthority is returned by LoadAuthority when the certificate is not the one of a Certificate Authority. |
| [`ErrRefused`](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#ErrRefused) | ErrRefused is returned by Renewer.SignCertificate for a Certificate Signing Request that the CSMS does not get signed. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Authority]: https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Authority
[Renewer.Run]: https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Renewer.Run
[Renewer.SignCertificate]: https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Renewer.SignCertificate
[Renewer]: https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Renewer
[Sender]: https://pkg.go.dev/github.com/evcorehq/reference-csms/renewal#Sender
