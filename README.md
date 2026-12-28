# reference-csms

[![CI](https://github.com/evcorehq/reference-csms/actions/workflows/ci.yml/badge.svg)](https://github.com/evcorehq/reference-csms/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/reference-csms.svg)](https://pkg.go.dev/github.com/evcorehq/reference-csms)
[![Go version](https://img.shields.io/github/go-mod/go-version/evcorehq/reference-csms?logo=go)](#requirements)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

> **This repository moved to [`tcsms`](https://github.com/evcorehq/tcsms) and is
> archived.** The new repository has the whole history. Change your imports to
> `github.com/evcorehq/tcsms`.

`reference-csms` is a small CSMS on top of the evcore OCPP engine: a
Decider with a token table, a token API and operator commands, for OCPP 1.6,
OCPP 2.0.1 and OCPP 2.1.

> **Status:** in development, before v1.0.0. The API can change in any
> commit. Other repositories pin this module by commit until v1.0.0.
> [CHANGELOG.md](CHANGELOG.md) lists each change.

## Overview

The evcore OCPP engine is pure OCPP. It speaks the protocol with the
Charging Stations and stores only what the protocol needs. It gives no
business answer of its own: it asks its CSMS through the Decider API.
Without a Decider, it sends the fallback the spec defines for each message.

`reference-csms` is the smallest CSMS that gives those answers. It keeps a
token table (the idTag of OCPP 1.6, the idToken of OCPP 2.0.1 and 2.1, each
with an authorization status), answers the engine's Decider calls from it,
offers a token API to manage the table, and sends operator commands to the
stations through the engine's Command API. With it, the engine runs a
charging session end to end.

It talks to the engine only through the public APIs of
[`ocppapi`](https://github.com/evcorehq/ocppapi). It imports no other
piece. That proves that the API is enough to build a CSMS on the engine.

| It does | It never does |
| --- | --- |
| Keep the token table in PostgreSQL 19 | Speak OCPP-J or hold a station socket: that is [`ocppgateway`](https://github.com/evcorehq/ocppgateway) |
| Answer the Decider calls of the engine: may this idTag or idToken charge | Store stations, their credentials or their protocol state: that is the engine, [`ocpp`](https://github.com/evcorehq/ocpp) |
| Offer a token API to add, change, list and remove tokens | Apply an OCPP rule: each rule lives in the types, messages or OCPP-J library of its version |
| Send operator commands to stations through the engine's Command API | Carry code that exists only for tests: test control lives in [`ocpp-conformance`](https://github.com/evcorehq/ocpp-conformance) |

`reference-csms` is one piece of the evcore OCPP engine. Every piece can be
used alone, by any project.

## Requirements

- Go 1.26 or later, to build.
- PostgreSQL 19 or later, to run.

## Usage

Run the program with its database URL. It runs its migrations at start.

```sh
go install github.com/evcorehq/reference-csms/cmd/reference-csms@latest
export OCPP_ENGINE_API_TOKEN=<the OCPP_API_TOKEN of the engine>
OCPP_DATABASE_URL=postgres://csms:secret@localhost:5432/csms reference-csms
```

Or build the container image:

```sh
docker build -t reference-csms .
docker run -p 8081:8081 -p 8082:8082 -e OCPP_ENGINE_API_TOKEN -e OCPP_DATABASE_URL=postgres://csms:secret@db:5432/csms reference-csms
```

| Setting | Required | Purpose |
| --- | --- | --- |
| `OCPP_DATABASE_URL` | Yes | The PostgreSQL 19 database. The tables live in the schema `reference_csms`, so the engine's database can hold them |
| `OCPP_OPERATOR_API_LISTEN_ADDRESS` | No | Where the HTTP API listens (the token API, the boot answers and the operator commands), as `host:port`. Default `:8081`: the engine's API takes `:8080` and its gateway `:9000`, so the three programs can run on one host |
| `OCPP_ENGINE_API_ADDRESS` | No | The engine's API (gRPC), where the operator commands go, as `host:port`. Default `localhost:8080`, the engine's own default |
| `OCPP_ENGINE_API_TOKEN` | Yes | The token of the engine's API: the same value as the engine's `OCPP_API_TOKEN` |
| `OCPP_ENGINE_API_CA_FILE` | No | PEM file with the CAs that signed the certificate of the engine's API. It turns on TLS |
| `OCPP_DECIDER_LISTEN_ADDRESS` | No | Where the Decider services of OCPP 1.6, OCPP 2.0.1 and OCPP 2.1 listen (gRPC, no TLS), as `host:port`. Default `:8082`. Point the engine's `OCPP_DECIDER_ADDRESS` at it |
| `OCPP_STATION_CA_CERT_FILE`, `OCPP_STATION_CA_KEY_FILE` | No | PEM files with the certificate and the private key of a test Certificate Authority, which signs the new certificates of the stations. Set both, or neither: then every `SignCertificate.req` of OCPP 1.6 and `SignCertificateRequest` of OCPP 2.0.1 and 2.1 is Rejected |
| `OCPP_V2G_CA_CERT_FILE`, `OCPP_V2G_CA_KEY_FILE` | No | PEM files with the certificate and the private key of a test V2G root or sub CA (ISO 15118). It signs the V2G certificates of the stations of OCPP 2.0.1 and 2.1, and the contract certificates of the drivers are valid only below it. Set both, or neither: then those requests are Rejected and no contract certificate is valid |
| `OCPP_CONTRACT_PROVIDER_URL` | No | The address of a contract certificate provider with the HTTP API of the Hubject Plug&Charge ecosystem, such as the [lab of octane-adapters](https://github.com/evcorehq/octane-adapters/blob/main/docs/lab.md). The requests of an EV for a contract certificate go there (OCPP 2.0.1 and 2.1, use cases M01 and M02). Its path `/token` gives the token, without a client id. Without this setting each request gets Failed |
| `OCPP_PUBLIC_URL` | No | The address where a driver reaches the HTTP API, such as `https://csms.example.com`. The receipts of OCPP 2.1 use it. Without it a station gets no receipt |
| `OCPP_WEB_PAYMENT_SECRET` | No | The secret that the stations share for the one-time password in their QR code (OCPP 2.1, use case C25). Without it no QR code is valid |
| `OCPP_PRICE_PER_KWH` | No | The price of one kWh with taxes, as a decimal such as `0.25`. With it a station of OCPP 2.0.1 or 2.1 gets the running cost with each meter reading of a transaction, and the final cost when it ends. `0` makes every transaction free. Without it the cost is not known, and the station gets none |
| `OCPP_LOG_LEVEL` | No | `debug`, `info` (default), `warn` or `error` |

### Load many stations

The engine refuses a station that it does not know. `reference-csms-load`
creates the stations of a list in the engine, and accepts their cards in the
token table. A fleet of [virtual-evse](https://github.com/evcorehq/virtual-evse)
writes its list:

```sh
go install github.com/evcorehq/reference-csms/cmd/reference-csms-load@latest
export OCPP_ENGINE_API_TOKEN=<token>
vevse fleet list --profile cp.json --output json | reference-csms-load
```

It uses `OCPP_ENGINE_API_ADDRESS`, `OCPP_ENGINE_API_CA_FILE` and
`OCPP_OPERATOR_API_ADDRESS` as the terminal UI does. Stations that the engine
already has stay as they are.

### Terminal UI

`reference-csms-tui` shows what the engine does, in the terminal: the Charge
Points, their connectors, the power of the fleet and each event as it
arrives. It reads the engine's Events API and needs no database, so it runs
beside the reference CSMS or without it.

![A tour of the screens: the fleet, a station, its conversation, a command, the tokens and a replay](docs/demo.gif)

The demo shows a simulated fleet. [`docs/demo.tape`](docs/demo.tape) records
it with [VHS](https://github.com/charmbracelet/vhs).

```sh
go install github.com/evcorehq/reference-csms/cmd/reference-csms-tui@latest
OCPP_ENGINE_API_ADDRESS=localhost:8080 OCPP_ENGINE_API_TOKEN=<token> reference-csms-tui
```

The Fleet screen has a card for each Charge Point, with the status of each
connector in the words of the spec, its power and its state of charge. The
Station screen shows one Charge Point: its BootNotification, the open
transaction, a graph of its meter values and the status history of each
connector. The Conversation screen draws its messages as a sequence diagram,
with every field of the selected one and what the spec says about it, and a
link to that section. The command window, over any screen, sends an operation
such as RemoteStartTransaction to the selected Charge Point and shows the
answer; the conversation shows it too. The Tokens screen changes the token
table, and lists the idTags of refused transactions.

A replay shows the past: every screen goes back to the fleet, the messages
and the graphs of that moment, and plays on from there. The TUI keeps the last
20,000 events, and gets new ones while it replays.

The terminal needs 80 by 24 cells or more.

| Key | What it does |
| --- | --- |
| `1`, `2`, `3`, `4` | Go to the Fleet, the Station, the Conversation or the Tokens screen |
| Arrows, or `h` `j` `k` `l` | Select a Charge Point |
| `enter` | Open the selected Charge Point, then its conversation; `esc` goes back |
| `tab` | On the Station screen: the next connector |
| `m` | On the Station screen: the next measurand of the graph |
| Up, down, `end` | On the Conversation screen: another message, or the newest one |
| `enter` | On the Conversation screen: fold or unfold a run of MeterValues |
| `pgup`, `pgdn` | On the Conversation screen: scroll the message |
| `/` | Find Charge Points by a part of their id. `enter` keeps the filter, `esc` drops it |
| `n`, `enter`, `d` | On the Tokens screen: add a token, change or delete the selected one |
| `a` | On any screen: accept the idTag of the newest refused transaction into the token table |
| `:` | Open the command window: type to find an operation, `enter` to open its form and to send it |
| `space` | Pause the screens; again to play on from there |
| `[`, `]` | In a replay: the event before or after. `[` also pauses |
| `{`, `}` | In a replay: a minute back or on. `{` also pauses |
| `s`, `L` | In a replay: the speed (×1, ×10 or ×60), and back to live |
| `?` | Show the keys |
| `q` | Quit |

The commands and the token changes go to the HTTP API of the reference CSMS at
`OCPP_OPERATOR_API_ADDRESS`, `localhost:8081` by default. Without it, the
other screens still work.

It shows OCPP 1.6 only.

It fits a dark and a light terminal, and `NO_COLOR` turns the colors off.
When the engine stops, the screen says so, and the program goes on after the
last event it got. The Events API carries no Heartbeat and no Authorize
message, so the screen does not show them.

What runs today:

| Part | Package | State |
| --- | --- | --- |
| Token table | [`token`](token) | The token type (printable ASCII, case insensitive) with its status and its group, the `Store` port and an in-memory store |
| Boot answers | [`boot`](boot) | The answer that each station gets when it boots, the `Store` port and an in-memory store |
| PostgreSQL store | [`postgres`](postgres) | Migrations, the token table and the boot answers, with sqlc |
| Decider logic | [`decider`](decider) | Answers the authorization of an idTag or idToken from the token table, and the boot of a station from the boot answers |
| Decider service, OCPP 1.6 | [`decider/ocpp16`](decider/ocpp16) | The OCPP 1.6 DeciderService of `ocppapi` over gRPC: BootNotification from the boot answers, idTagInfo with parentIdTag of Authorize, StartTransaction and StopTransaction from the token table (unknown idTag: Invalid), DataTransfer UnknownVendorId, SignCertificate Accepted when `renewal` accepts the request |
| Decider service, OCPP 2.0.1 | [`decider/ocpp201`](decider/ocpp201) | The OCPP 2.0.1 DeciderService of `ocppapi` over gRPC: BootNotification from the boot answers, idTokenInfo with groupIdToken of Authorize and TransactionEvent from the token table (unknown idToken: Unknown; type NoAuthorization: Accepted), the running and the final totalCost of a transaction from `cost`, DataTransfer UnknownVendorId, SignCertificate Accepted when `renewal` accepts the request. For ISO 15118: the status of a contract certificate from `contract`, a contract for an EV, and the charging needs and the schedule of an EV from `charging` |
| Decider service, OCPP 2.1 | [`decider/ocpp21`](decider/ocpp21) | The OCPP 2.1 DeciderService of `ocppapi` over gRPC. It answers as the one of OCPP 2.0.1 does, and gives the answers of the new profiles: transaction limits, tariffs, energy transfers, charging needs, contract certificates, payments and event streams |
| Total cost | [`cost`](cost) | The running and the final cost of a transaction of OCPP 2.0.1 or 2.1: its energy, from the engine's Data API, times one price per kWh |
| Running transactions, OCPP 2.0.1 and 2.1 | [`charging`](charging) | The charging profile for the needs of an EV and, in OCPP 2.1, the limit of a transaction and the values of a dynamic profile ([ADR 0007](docs/adr/0007-transactions-in-memory.md)) |
| Contracts, OCPP 2.0.1 and 2.1 | [`contract`](contract) | Checks a contract certificate with its OCSP responder (Plug & Charge), and offers test contracts to an EV ([ADR 0006](docs/adr/0006-ocsp-for-contract-certificates.md)) |
| Payments, OCPP 2.1 | [`payment`](payment) | Test payments at a terminal or behind a QR code. No money moves |
| Token API | [`tokenapi`](tokenapi) | Add, change, read, list and remove tokens over HTTP, in JSON |
| Boot answer API | [`bootapi`](bootapi) | Read and set the boot answer of a station over HTTP, in JSON |
| Charging API | [`chargingapi`](chargingapi) | Set the limit of a transaction, and turn the charging profiles for an EV off, over HTTP |
| Payment API | [`paymentapi`](paymentapi) | The call of a payment terminal, the page behind a QR code and the receipts, over HTTP |
| Engine connection | [`engineapi`](engineapi) | The gRPC connection to the engine's APIs, with its token and TLS. Any Go CSMS can use it |
| Operator commands | [`commandapi`](commandapi) | `POST /stations/{id}/commands/{action}` with the spec's request payload: the operations the CSMS sends in the OCPP version of the station, through the engine's Command API; the answer is the station's response payload. It splits a list that is longer than the station's `ItemsPerMessage` (OCPP 2.0.1 and 2.1) |
| Certificate renewal | [`renewal`](renewal) | Checks the Certificate Signing Request of a station, signs it with a test Certificate Authority and sends the certificate with CertificateSigned ([ADR 0005](docs/adr/0005-test-certificate-authority.md)) |
| Fleet state | [`fleet`](fleet) | The state of the Charge Points, rebuilt from the engine's Events API. The terminal UI draws it |
| Load command | `cmd/reference-csms-load` | Creates the stations of a list in the engine, and their cards in the token table |
| Terminal UI | `cmd/reference-csms-tui` | The Fleet, Station, Conversation and Tokens screens, the command window and the replay ([ADR 0003](docs/adr/0003-terminal-ui-with-charm.md)) |

The Decider in Go:

```go
var tokens token.MemoryStore

_ = tokens.Put(ctx, token.Token{
    ID: "CARD-1", Status: token.StatusBlocked, GroupID: "FLEET",
})

found, err := decider.New(&tokens, new(boot.MemoryStore)).
    Authorize(ctx, "card-1")
// found.Status is Blocked: idTag and idToken are case insensitive.
```

The token API, with `curl`. The id in the path is percent-encoded:

```sh
curl -X PUT localhost:8081/tokens/CARD-1 -d '{"status":"Accepted"}'
# {"id":"CARD-1","status":"Accepted"}
curl localhost:8081/tokens
# [{"id":"CARD-1","status":"Accepted"}]
curl -X DELETE localhost:8081/tokens/card-1
```

| Route | Answer |
| --- | --- |
| `GET /tokens` | 200, every token, ordered by id in lower case |
| `GET /tokens/{id}` | 200, the token; 404 when there is none |
| `PUT /tokens/{id}` with `{"status": "...", "groupId": "..."}` | `groupId` is optional: parentIdTag in OCPP 1.6, groupIdToken in OCPP 2.0.1 and 2.1. 200, the token stored; it adds the token or replaces the one with the same id, in any case |
| `DELETE /tokens/{id}` | 204; 404 when there is none |

For OCPP 2.1 a token can say more about its driver: `balance`, the money on a
prepaid card; `tariff`, the TariffType of the spec; and `energyTransfer`, the
energy transfers that the driver may use:

```sh
curl -X PUT localhost:8081/tokens/CARD-2 -d '{"status":"Accepted",
  "balance":20,"tariff":{"tariffId":"T1","currency":"EUR"},
  "energyTransfer":["AC_three_phase","AC_BPT"]}'
```

The answer that a station gets when it boots, with `curl`. Without one the
station is Accepted, with a heartbeat interval of 60 seconds:

```sh
curl -X PUT localhost:8081/stations/CS001/boot-notification \
  -d '{"status":"Pending","interval":300}'
# {"status":"Pending","interval":300}
curl localhost:8081/stations/CS001/boot-notification
```

An operator command, with `curl`. The body and the answer are the
payloads of the spec, with its enumeration values:

```sh
curl -X POST localhost:8081/stations/CP001/commands/Reset -d '{"type":"Soft"}'
# {"status":"Accepted"}
```

The OCPP version is the one of the last connection of the station. The
operations are those that the CSMS sends in that version, for example
`ChangeConfiguration` in OCPP 1.6 and `SetVariables` in OCPP 2.0.1 and 2.1. The
answer is 400 for a payload the spec refuses, 404 for a station that the
engine does not have or an action that its version does not have, 409 when
the station is not accepted yet, so OCPP 2.x forbids the command, 502 when
the station answers with a CALLERROR, 503 when the station is not connected
and 504 when it does not answer in time.

For the stations of OCPP 2.1 the HTTP API has these routes too:

| Route | What it does |
| --- | --- |
| `PUT /stations/{id}/transaction-limit` with `{"maxEnergy": 10000}` | Sets the limit of the transaction, in `maxCost`, `maxEnergy` (Wh), `maxTime` (s) or `maxSoC` (%). The station gets it in the response to its next event. 204, or 409 when the station did not report the limit in `TxCtrlr.SupportedLimits` (E16.FR.12): read that variable with GetVariables first |
| `PUT /stations/{id}/charging-profiles` with `{"provide": false}` | Turns off the charging profiles for the needs of an EV, or on again, in OCPP 2.0.1 too. 204 |
| `POST /stations/{id}/payments` with `{"evseId": 1, "limit": {"maxCost": 50}}` | A payment terminal authorized a card: starts the transaction. 200 with `pspRef` and `status` |
| `GET /pay/{station}/{evse}/{totp}/{version}` | The page behind the QR code of a station. The query can have `maxenergy`, `maxtime` and `maxcost` |
| `GET /receipts/{pspRef}` | The receipt of a payment |

The HTTP API has no authentication and no TLS, and by default it listens
on every interface. Serve it only on a trusted network, such as a test rig
or the host of a demo.

A refused request gets `{"error": "..."}`: 400 for an invalid id, status
or body, 404, 405, 413 for a body over 64 KiB, and 500 when the store
fails.

## Dependencies

The standard library comes first. This module uses only these outside
modules:

| Module | Why |
| --- | --- |
| [`github.com/jackc/pgx/v5`](https://github.com/jackc/pgx) | The PostgreSQL driver, used only behind `database/sql` (plan "Technical stack") |
| [`github.com/golang-migrate/migrate/v4`](https://github.com/golang-migrate/migrate) | Runs the SQL migrations on start ([ADR 0004](docs/adr/0004-golang-migrate.md)). The standard library has no migration tool; this one replaced 240 lines of our own, and its command line tool repairs a failed migration. It adds one more module, `jackc/pgerrcode`. Only `postgres` imports it |
| [`github.com/evcorehq/ocppapi`](https://github.com/evcorehq/ocppapi) | The Decider and Command APIs of OCPP 1.6, the only engine piece this CSMS imports (plan "Repositories and modules") |
| [`google.golang.org/grpc`](https://github.com/grpc/grpc-go) | The gRPC server of the Decider service and the client of the engine's Command API (ADR 0014 in evcorehq/ocpp) |
| [`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto/ocsp) | Only its package `ocsp`: the OCSP requests and responses of contract certificates ([ADR 0006](docs/adr/0006-ocsp-for-contract-certificates.md)). The standard library has none |
| [`google.golang.org/protobuf`](https://github.com/protocolbuffers/protobuf-go) | protojson and protoreflect: the spec's JSON payload of an operator command to and from the Command API's messages |
| [`charm.land/bubbletea/v2`](https://github.com/charmbracelet/bubbletea) | Terminal UI only: the program loop, the keys and the screen ([ADR 0003](docs/adr/0003-terminal-ui-with-charm.md)) |
| [`charm.land/lipgloss/v2`](https://github.com/charmbracelet/lipgloss) | Terminal UI only: colors and layout (ADR 0003) |
| [`charm.land/bubbles/v2`](https://github.com/charmbracelet/bubbles) | Terminal UI only: the key help and the text field (ADR 0003) |
| [`charm.land/huh/v2`](https://github.com/charmbracelet/huh) | Terminal UI only: the forms of the operator commands and of the tokens (ADR 0003) |
| [`github.com/charmbracelet/harmonica`](https://github.com/charmbracelet/harmonica) | Terminal UI only: the springs that move the numbers (ADR 0003) |
| [`charm.land/glamour/v2`](https://github.com/charmbracelet/glamour) | Terminal UI only: the quotes of the spec, which are Markdown (ADR 0003) |
| [`github.com/evcorehq/testkit`](https://github.com/evcorehq/testkit) | Tests only: `testdb` gives each integration test its own PostgreSQL 19 database, in a container started with [testcontainers-go](https://github.com/testcontainers/testcontainers-go) ([ADR 0001](docs/adr/0001-testcontainers-for-integration-tests.md)) |

[sqlc](https://sqlc.dev) v1.31.1 is a build tool, not a dependency. It
generates `postgres/gen` from the SQL in `postgres/queries` and
`postgres/migrations`.

## Migrations

The program applies the SQL files of
[`postgres/migrations`](postgres/migrations) when it starts, with
[golang-migrate](https://github.com/golang-migrate/migrate). The table
`reference_csms.migration` holds the version.

A database made before the change to golang-migrate has the table
`reference_csms.schema_migration`. The program cannot use it: drop the
schema `reference_csms`, or create an empty database.

When a migration fails or the program is killed while one runs, the version
table marks that version as `dirty` and the program refuses to start. To
repair it:

1. Check whether the change of that version is in the database. PostgreSQL
   rolls a failed migration back, so normally it is not.
2. Set the version in SQL: the version before the failed one if the change
   is not there, or the failed version if it is.

   ```sql
   UPDATE reference_csms.migration SET version = 2, dirty = false;
   ```

   When the failed version is 1 and its change is not there, empty the
   table instead: `DELETE FROM reference_csms.migration;`.

3. Start the program again.

## Tests

[docs/testing.md](docs/testing.md) is the testing policy: the test levels,
what a change owes, and how to run each level. Unit tests are `*_test.go`,
functional tests `*_functional_test.go`, integration tests
`*_integration_test.go`; each file's build constraint matches its name.
Integration tests run on PostgreSQL 19 in a container, so they need
Docker; without it, a plain `go test ./...` skips them.

```sh
make check          # Lint, unit, functional and integration tests, build
make test-coverage  # Every level under -race, each package held to its floor
```

[AGENTS.md](AGENTS.md) lists every `make` target.

## Documentation

- [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms): the API
  reference and the runnable examples.
- [docs/](docs/README.md): design notes, the testing policy and
  architecture decision records.
- [AGENTS.md](AGENTS.md): the commands and rules for people and coding
  agents who change this repository.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). By opening a pull request you accept
the [Contributor License Agreement](CLA.md).

## License

[MIT](LICENSE), copyright Alexis Sánchez.
