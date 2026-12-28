# payment

```go
import "github.com/evcorehq/reference-csms/payment"
```

Package payment handles the ad hoc payments of OCPP 2.1: the ones at a payment
terminal of a station (use cases C18 to C22), at a stand-alone payment terminal
(C24) and on the web page behind a QR code (C25).

[Payments] starts a transaction for a payment, gives it its limit, and keeps the
settlement for the receipt. [ValidateTOTP] checks the one-time password of a QR
code, and [IsVATNumber] a VAT number.

It is for tests and demos. No payment service provider is behind it, so no money
moves: a payment is authorized as soon as someone asks for it. The payments live
in memory and are gone when the program stops.

## Example

```go
fmt.Println(payment.IsVATNumber("NL123456789B01"))
fmt.Println(payment.IsVATNumber("123456789"))
```

Output:

```text
true
false
```

## Reference

| Name | What it is |
| --- | --- |
| [`IsVATNumber`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#IsVATNumber) | IsVATNumber reports whether number has the form of a VAT number of the European Union (C18.FR.09). |
| [`TOTP`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#TOTP) | TOTP returns the one-time password for a shared secret at a moment: the "TOTP algorithm, version 1" of use case C25. |
| [`ValidateTOTP`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#ValidateTOTP) | ValidateTOTP reports whether password is the one of now, of the interval before or of the one after (C25, "Validation of TOTP"). |
| [`Limits`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Limits) | Limits takes the limit of the transaction that a payment starts. |
| [`Order`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Order) | Order is what a driver pays for. |
| [`Payment`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Payment) | Payment is one payment. |
| [`Payments`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Payments) | Payments holds the payments. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#New) | New returns a Payments that starts the transactions through engine, a connection to the APIs of the engine, and gives their limits to limits. |
| [`Status`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Status) | Status is the state of a payment. |
| [`Authorized`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Authorized) |  |
| [`Settled`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Settled) | Settled: the cost of the transaction is paid. |
| [`Canceled`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Canceled) | Canceled: the reserved amount is free again, with no cost. |
| [`Rejected`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Rejected) | Rejected: the payment service provider refused the settlement. |
| [`Failed`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Failed) | Failed: the settlement failed. |
| [`TOTPValidity`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#TOTPValidity) | TOTPValidity is how long a password is new: the Variable ValidityTime. |
| [`TOTPLength`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#TOTPLength) | TOTPLength is the number of characters: the Variable Length. |
| [`DirectPayment`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#DirectPayment) | DirectPayment is the type of an idToken that is the reference of a payment. |
| [`ErrRejected`](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#ErrRejected) | ErrRejected is returned by Payments.Start when the station refuses the transaction. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/payment).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[IsVATNumber]: https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#IsVATNumber
[Payments]: https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#Payments
[ValidateTOTP]: https://pkg.go.dev/github.com/evcorehq/reference-csms/payment#ValidateTOTP
