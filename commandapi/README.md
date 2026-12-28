# commandapi

```go
import "github.com/evcorehq/reference-csms/commandapi"
```

Package commandapi serves the operator commands of the reference CSMS over HTTP.
An operator, or a test rig that plays the operator, asks the CSMS to send an
OCPP operation to a station; the CSMS sends it through the Command API of the
engine (packages github.com/evcorehq/ocppapi/ocpp16/command,
github.com/evcorehq/ocppapi/ocpp201/command and
github.com/evcorehq/ocppapi/ocpp21/command) and returns the station's answer.

There is one route:

```text
POST /stations/{id}/commands/{action}
```

id is the identity of the station, percent-encoded. action is the name the spec
gives the operation, one of those that the CSMS sends in the OCPP version of the
station. The version is the one of its last connection, and the handler asks the
engine for it (Administration API, GetStation).

- OCPP 1.6: the operations that the Central System initiates (chapter 5) and
  those of the OCPP 1.6 Security Whitepaper.
- OCPP 2.0.1 and 2.1: the messages that the CSMS sends (Part 2, chapter
  Messages).

The body is the JSON payload of the action's .req message, written as the spec
writes it, and the answer is the payload of the .conf message that the station
sent:

```text
POST /stations/CP001/commands/Reset
{"type": "Soft"}

200 {"status": "Accepted"}
```

Commands to one station run one after the other, as the engine sends them.

The package reference also explains:

- [The limit of a list](https://pkg.go.dev/github.com/evcorehq/reference-csms/commandapi#hdr-The_limit_of_a_list)
- [Errors](https://pkg.go.dev/github.com/evcorehq/reference-csms/commandapi#hdr-Errors)

## Example

The operator asks the CSMS to soft-reset Charge Point CP001.

```go
package main

import (
    "context"
    "fmt"
    "io"
    "net"
    "net/http"
    "net/http/httptest"
    "strings"

    "github.com/evcorehq/ocppapi/admin"
    "github.com/evcorehq/ocppapi/ocpp16/command"
    "github.com/evcorehq/reference-csms/commandapi"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

// engine stands in for the engine's Command API: it accepts every Reset.
type engine struct {
    command.UnimplementedCommandServiceServer
}

func (engine) Reset(
    context.Context,
    *command.ResetRequest,
) (*command.ResetResponse, error) {
    return &command.ResetResponse{
        Status: command.ResetStatus_RESET_STATUS_ACCEPTED,
    }, nil
}

// stations stands in for the engine's Administration API: every station uses
// OCPP 1.6.
type stations struct {
    admin.UnimplementedAdministrationServiceServer
}

func (stations) GetStation(
    context.Context,
    *admin.GetStationRequest,
) (*admin.GetStationResponse, error) {
    station := new(admin.Station)
    station.Subprotocol = "ocpp1.6"

    return &admin.GetStationResponse{Station: station}, nil
}

// The operator asks the CSMS to soft-reset Charge Point CP001.
func main() {
    ctx := context.Background()

    listener, _ := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
    server := grpc.NewServer()
    command.RegisterCommandServiceServer(server, engine{
        UnimplementedCommandServiceServer: command.
            UnimplementedCommandServiceServer{},
    })

    admin.RegisterAdministrationServiceServer(server, stations{
        UnimplementedAdministrationServiceServer: admin.
            UnimplementedAdministrationServiceServer{},
    })

    go func() { _ = server.Serve(listener) }()

    defer server.Stop()

    conn, _ := grpc.NewClient(
        listener.Addr().String(),
        grpc.WithTransportCredentials(insecure.NewCredentials()),
    )
    defer func() { _ = conn.Close() }()

    api := httptest.NewServer(
        commandapi.NewHandler(conn),
    )
    defer api.Close()

    request, _ := http.NewRequestWithContext(
        ctx, http.MethodPost, api.URL+"/stations/CP001/commands/Reset",
        strings.NewReader(`{"type":"Soft"}`),
    )

    response, err := http.DefaultClient.Do(request)
    if err != nil {
        fmt.Println(err)

        return
    }

    defer func() { _ = response.Body.Close() }()

    body, _ := io.ReadAll(response.Body)
    fmt.Print(response.StatusCode, " ", string(body))
}
```

Output:

```text
200 {"status":"Accepted"}
```

## Reference

| Name | What it is |
| --- | --- |
| [`NewHandler`](https://pkg.go.dev/github.com/evcorehq/reference-csms/commandapi#NewHandler) | NewHandler returns an http.Handler that serves the operator commands through engine, a connection to the APIs of the engine (package engineapi). |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/commandapi).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
