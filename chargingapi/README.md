# chargingapi

```go
import "github.com/evcorehq/reference-csms/chargingapi"
```

Package chargingapi is the HTTP API that the operator of the reference CSMS uses
to steer the transactions of a Charging Station of OCPP 2.1.

```text
PUT /stations/{id}/transaction-limit
```

sets the limit of the transaction on the station (use case E16). The body is a
TransactionLimitType as the spec writes it, with one or more of maxCost,
maxEnergy (Wh), maxTime (s) and maxSoC (%). The station gets it once, in the
response to its next TransactionEventRequest, so an operator can also set it
before the transaction starts:

```text
{"maxEnergy": 10000}
```

It answers 409 when the station did not report the limit in the variable
SupportedLimits of its TxCtrlr, because the CSMS must not send that limit
(E16.FR.12). Read the variable with GetVariables first.

```text
PUT /stations/{id}/charging-profiles
```

turns the charging profiles for the charging needs of an EV off or on (use cases
K15 to K20). They are on at the start:

```text
{"provide": false}
```

Both answer 204, 400 for an invalid body, 405 for another method and 413 for a
body over 64 KiB. Errors have the body {"error": "..."}. The settings live in
memory and are gone when the program stops.

The API has no authentication of its own.

## Example

An operator turns the charging profiles of a station off, and sets a limit that
the station did not report as supported.

```go
// New takes the connection to the engine, which this example does not use.
handler := chargingapi.NewHandler(charging.New(nil))

for _, setting := range [][2]string{
    {"/stations/CS001/charging-profiles", `{"provide": false}`},
    {"/stations/CS001/transaction-limit", `{"maxEnergy": 10000}`},
} {
    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut, setting[0],
        strings.NewReader(setting[1]),
    )
    answer := httptest.NewRecorder()
    handler.ServeHTTP(answer, request)
    fmt.Println(answer.Code)
}
```

Output:

```text
204
409
```

## Reference

| Name | What it is |
| --- | --- |
| [`NewHandler`](https://pkg.go.dev/github.com/evcorehq/reference-csms/chargingapi#NewHandler) | NewHandler returns an http.Handler that serves LimitPath and ProfilesPath on sessions. |
| [`Sessions`](https://pkg.go.dev/github.com/evcorehq/reference-csms/chargingapi#Sessions) | Sessions takes the settings of the operator. |
| [`LimitPath`](https://pkg.go.dev/github.com/evcorehq/reference-csms/chargingapi#LimitPath) | LimitPath is the route of the transaction limit. |
| [`ProfilesPath`](https://pkg.go.dev/github.com/evcorehq/reference-csms/chargingapi#ProfilesPath) | ProfilesPath is the route that turns the charging profiles on and off. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/chargingapi).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
