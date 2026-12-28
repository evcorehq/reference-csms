# tokenapi

```go
import "github.com/evcorehq/reference-csms/tokenapi"
```

Package tokenapi serves the token API of the reference CSMS over HTTP.

The token API manages the token table of package token: the identifiers that
drivers present (idTag in OCPP 1.6, idToken in OCPP 2.0.1 and 2.1) and the
authorization status the operator gives each one. An operator, or a test rig
that plays the operator, provisions tokens through it before a driver charges.

The API speaks JSON. A token is an object with its id and its status:

```text
{"id": "CARD-1", "status": "Accepted"}
```

A token of a group also has groupId, the parentIdTag of OCPP 1.6 and the
groupIdToken of OCPP 2.0.1 and 2.1.

Three members say what the CSMS knows about the driver. Only OCPP 2.1 uses them:

- balance is the money on a prepaid card (use case C17), such as 20.
- tariff is the TariffType of the driver, as the spec writes it (I08).
- energyTransfer lists the energy transfers that the driver may use
  (EnergyTransferModeEnumType, Q01), such as \["AC_BPT"\]. Without it each one
  that only charges is allowed.

The routes are:

```text
GET    /tokens       200 with every token, ordered by id in lower case
GET    /tokens/{id}  200 with the token, 404 when there is none
PUT    /tokens/{id}  200 with the token it stored: adds the token, or
                     replaces the one with the same id; the body is
                     {"status": "..."}, with the other members
DELETE /tokens/{id}  204, 404 when there is none
```

The id in the path is percent-encoded, so an id that holds a slash or a space
still fits in one path segment. Ids are case insensitive, as idTag and idToken
are: PUT /tokens/card-1 replaces CARD-1 and keeps the new case. A status is one
of Accepted, Blocked, Expired and Invalid.

A request the API refuses gets a JSON object with one member, error: 400 for an
invalid id, status or body, 404 for an unknown id, 405 for a method the route
does not have, 413 for a body over 64 KiB and 500 when the store fails. The text
of a 500 never holds the store's error, which can name the database; the API
logs nothing and returns only that the store failed.

The API has no authentication and no TLS. Serve it only on a trusted network,
such as a test rig or the host of a demo: anyone who reaches it can give any
token any status.

## Example

The operator provisions a card, then reads the token table.

```go
package main

import (
    "context"
    "fmt"
    "io"
    "net/http"
    "net/http/httptest"
    "strings"

    "github.com/evcorehq/reference-csms/token"
    "github.com/evcorehq/reference-csms/tokenapi"
)

// send sends one request and prints the answer's body.
func send(ctx context.Context, method, url, body string) {
    request, err := http.NewRequestWithContext(
        ctx, method, url, strings.NewReader(body),
    )
    if err != nil {
        fmt.Println(err)

        return
    }

    response, err := http.DefaultClient.Do(request)
    if err != nil {
        fmt.Println(err)

        return
    }

    defer func() { _ = response.Body.Close() }()

    answer, _ := io.ReadAll(response.Body)
    fmt.Print(string(answer))
}

// The operator provisions a card, then reads the token table.
func main() {
    ctx := context.Background()

    var tokens token.MemoryStore

    server := httptest.NewServer(tokenapi.NewHandler(&tokens))
    defer server.Close()

    send(ctx, http.MethodPut, server.URL+"/tokens/CARD-1",
        `{"status":"Accepted"}`)
    send(ctx, http.MethodGet, server.URL+"/tokens", "")
}
```

Output:

```text
{"id":"CARD-1","status":"Accepted"}
[{"id":"CARD-1","status":"Accepted"}]
```

## Reference

| Name | What it is |
| --- | --- |
| [`NewHandler`](https://pkg.go.dev/github.com/evcorehq/reference-csms/tokenapi#NewHandler) | NewHandler returns an http.Handler that serves the token API on tokens. |
| [`Token`](https://pkg.go.dev/github.com/evcorehq/reference-csms/tokenapi#Token) | Token is a token as the API reads and writes it in JSON. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/tokenapi).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
