# reference-csms-tui

```sh
go install github.com/evcorehq/reference-csms/cmd/reference-csms-tui@latest
```

Command reference-csms-tui shows what the evcore OCPP engine does, in the
terminal: the Charge Points, their connectors and transactions, and each event
as it arrives.

It reads the engine's Events API and has no database and no server of its own,
so it runs beside the reference CSMS or without it. It reads its settings from
the environment:

```text
OCPP_ENGINE_API_ADDRESS
                   Optional. The engine's API, as host:port (gRPC). The
                   default is localhost:8080, the engine's own
                   default.
OCPP_ENGINE_API_TOKEN
                   Required. The token of the engine's API: its
                   OCPP_API_TOKEN.
OCPP_ENGINE_API_CA_FILE
                   Optional. A PEM file with the CAs that signed the
                   certificate of the engine's API. It turns on TLS.
OCPP_OPERATOR_API_ADDRESS
                   Optional. The HTTP API of the reference CSMS, as
                   host:port, where the commands go. The default is
                   localhost:8081, its own default. Without it, the
                   screens still work.
NO_COLOR           Optional. Any value turns the colors off. Every
                   status also has a symbol and its name.
```

When the engine stops, the program waits for it, and goes on after the last
event it got. Press q to quit.

This package is part of [`reference-csms`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
