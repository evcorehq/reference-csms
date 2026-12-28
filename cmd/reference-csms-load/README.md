# reference-csms-load

```sh
go install github.com/evcorehq/reference-csms/cmd/reference-csms-load@latest
```

Command reference-csms-load creates many stations at once: it adds each one to
the evcore OCPP engine, and its card to the token table of the reference CSMS.
The engine refuses a station that it does not know, so load the stations before
they connect.

It reads the stations from its standard input, as a JSON array:

```text
[{"station_id": "cp001", "card": "EC000001",
  "basic_auth_password": "00112233445566778899aabbccddeeff"}]
```

The card is the idTag that the station presents, and is accepted. The password
is the AuthorizationKey of OCPP 1.6, 16 to 20 bytes in hexadecimal: a station
with one gets security profile 1, and one without gets profile 0. Both members
are optional. The command fleet list of vevse, from
github.com/evcorehq/virtual-evse, writes this format:

```text
vevse fleet list --profile cp.json --output json | reference-csms-load
```

A station that the engine already has stays as it is, so the same list can be
loaded again. The command stops at the first error.

It reads its settings from the environment:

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
                   host:port. The default is localhost:8081, its own
                   default.
```

This package is part of [`reference-csms`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
