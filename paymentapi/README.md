# paymentapi

```go
import "github.com/evcorehq/reference-csms/paymentapi"
```

Package paymentapi is the HTTP side of the ad hoc payments of package payment.

```text
POST /stations/{id}/payments
```

is the call of a stand-alone payment terminal that authorized a card (use case
C24). The CSMS starts the transaction with RequestStartTransaction, and gives it
the limit:

```text
{"evseId": 1, "cardLast4Digits": "1234", "limit": {"maxCost": 50}}
```

The answer is 200 with {"pspRef": "...", "status": "Authorized"}, and the status
Canceled when the station does not start it. 400 is an invalid body.

```text
GET /pay/{station}/{evse}/{totp}/{version}
```

is the page behind the QR code of a station (C25). The URL template of the
station is the public address with this path. The query can have maxenergy (Wh),
maxtime (s) and maxcost. A URL with a wrong one-time password, or without one of
its parts, gets a page that says that the QR code is not valid, and starts
nothing. A valid one gets the page of a test payment service provider, where the
driver authorizes the payment; that starts the transaction.

```text
GET /receipts/{pspRef}
```

is the receipt of a payment (C21.FR.03).

No payment service provider is behind it, and no money moves. The API of the
terminal has no authentication of its own.

## Example

A driver opens an old QR code. Its one-time password is wrong, so the page says
so and starts nothing.

```go
// A program passes the Payments of package payment. This page needs none.
handler := paymentapi.NewHandler(nil, "the shared secret")

request := httptest.NewRequestWithContext(
    context.Background(), http.MethodGet,
    "/pay/CS001/1/00000000/1", http.NoBody,
)
answer := httptest.NewRecorder()
handler.ServeHTTP(answer, request)

fmt.Println(answer.Code)
fmt.Println(strings.Contains(answer.Body.String(), "not valid"))
```

Output:

```text
404
true
```

## Reference

| Name | What it is |
| --- | --- |
| [`NewHandler`](https://pkg.go.dev/github.com/evcorehq/reference-csms/paymentapi#NewHandler) | NewHandler returns an http.Handler that serves the three routes on payments. |
| [`Payments`](https://pkg.go.dev/github.com/evcorehq/reference-csms/paymentapi#Payments) | Payments starts and gives the payments. |
| [`TerminalPath`](https://pkg.go.dev/github.com/evcorehq/reference-csms/paymentapi#TerminalPath) | TerminalPath is the route of a stand-alone payment terminal. |
| [`WebPath`](https://pkg.go.dev/github.com/evcorehq/reference-csms/paymentapi#WebPath) | WebPath is the root of the pages behind a QR code. |
| [`ReceiptPath`](https://pkg.go.dev/github.com/evcorehq/reference-csms/paymentapi#ReceiptPath) | ReceiptPath is the root of the receipts. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/paymentapi).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
