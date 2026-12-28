# bootapi

```go
import "github.com/evcorehq/reference-csms/bootapi"
```

Package bootapi serves the answer that a station gets when it boots, over HTTP.
The operator accepts, holds or refuses a station with it, in every OCPP version.

There is one route:

```text
GET /stations/{id}/boot-notification  200 with the answer
PUT /stations/{id}/boot-notification  200 with the answer it stored
```

id is the station identity, percent-encoded. An answer is an object with the
registration status, which is Accepted, Pending or Rejected, and the interval in
seconds:

```text
{"status": "Pending", "interval": 300}
```

The answer holds for every BootNotification of the station until the next PUT. A
station that the operator never set is Accepted. The station gets a new answer
when it boots again: the CSMS can ask for that with TriggerMessage.

A request the API refuses gets a JSON object with one member, error: 400 for an
invalid status, interval or body, 405 for another method, 413 for a body over 64
KiB and 500 when the store fails.

The API has no authentication and no TLS. Serve it only on a trusted network,
such as a test rig or the host of a demo.

## Example

The operator holds a station: it gets Pending when it boots.

```go
package main

import (
    "context"
    "fmt"
    "net/http"
    "net/http/httptest"
    "strings"

    "github.com/evcorehq/reference-csms/boot"
    "github.com/evcorehq/reference-csms/bootapi"
)

const path = "/stations/CS%201/boot-notification"

// call sends one request to an API on answers.
func call(
    ctx context.Context, answers boot.Store, method, body string,
) (int, string) {
    recorder := httptest.NewRecorder()

    bootapi.NewHandler(answers).ServeHTTP(
        recorder, httptest.NewRequestWithContext(
            ctx, method, path, strings.NewReader(body),
        ),
    )

    return recorder.Code, strings.TrimSpace(recorder.Body.String())
}

func main() {
    var answers boot.MemoryStore

    ctx := context.Background()

    fmt.Println(call(ctx, &answers, http.MethodGet, ""))
    fmt.Println(call(ctx, &answers, http.MethodPut,
        `{"status":"Pending","interval":5}`))

    answer, _ := answers.Get(ctx, "CS 1")
    fmt.Println(answer.Status, answer.Interval)
}
```

Output:

```text
200 {"status":"Accepted","interval":60}
200 {"status":"Pending","interval":5}
Pending 5
```

## Reference

| Name | What it is |
| --- | --- |
| [`NewHandler`](https://pkg.go.dev/github.com/evcorehq/reference-csms/bootapi#NewHandler) | NewHandler returns an http.Handler that serves the route Path on answers. |
| [`Answer`](https://pkg.go.dev/github.com/evcorehq/reference-csms/bootapi#Answer) | Answer is a boot answer as the API reads and writes it in JSON. |
| [`Path`](https://pkg.go.dev/github.com/evcorehq/reference-csms/bootapi#Path) | Path is the pattern of the route, as http.ServeMux takes it. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/bootapi).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
