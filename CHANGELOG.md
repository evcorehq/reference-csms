# Changelog

All notable changes to this project are listed in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
with the section names of Conventional Changelog. The project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Documentation

- The README points to `tcsms`, which replaces this repository.

## [v0.1.0] - 2026-12-28

The first release. The API can change in any version before v1.0.0.

### ⚠ BREAKING CHANGES

- `decider/ocpp201.NewServer` takes a `Services` with the parts of the CSMS that
  give the answers, as the one of OCPP 2.1 does.
- `contract.Provider` replaces `contract.Offers`, and `decider/ocpp21.Contracts`
  takes a context and returns an error. The requests of an EV for a contract
  certificate (OCPP 2.1, M01 and M02) go to the provider in the new setting
  `OCPP_CONTRACT_PROVIDER_URL`. Before, each one got a fixed text that is no EXI
  message. Without the setting the answer is Failed.
- `decider/ocpp21.NewServer` takes a `Services` with the parts of the CSMS that
  give the answers, in place of a `Costs` and a `Signer`.
- `token.Token` has an `Account`: the balance, the tariff and the energy
  transfers of the driver.
- `cost.NewCalculator` and `cost.Transactions` are now `cost.NewCalculator201`
  and `cost.Transactions201`, next to the ones of OCPP 2.1.
- `renewal.Sender` takes the requestId of the request, or nil.
- `decider/ocpp201.NewServer` takes a `Costs`, which gives the total cost of a
  transaction, and a `Signer`. Pass nil for a cost that is not known, and to
  reject the Certificate Signing Requests.
- `renewal.New` takes a `Sender`: `renewal.OCPP16` or `renewal.OCPP201` of the
  engine's Command API. `renewal.Commands` is now `renewal.Commands16`.
- `decider.New` takes a `boot.Store` too, and `Decider.Authorize` returns the
  `token.Token`, not only its status.
- `token.Token` and `tokenapi.Token` have a `GroupID`.
- `commandapi.NewHandler` takes the connection to the engine
  (`grpc.ClientConnInterface`), because it serves two versions of the Command
  API. A station that the engine does not have is 404, and one that never
  connected is 503.
- `decider/ocpp16.HeartbeatInterval` is gone: the interval comes from package
  `boot`.
- `decider/ocpp16.NewServer` takes a `Signer`, which gets the Certificate
  Signing Requests signed. Pass nil to reject them.
- `OCPP_ENGINE_API_TOKEN` is required in both programs: the engine asks for a
  token with each request. `OCPP_ENGINE_API_CA_FILE` turns on TLS. The new
  package `engineapi` makes the connection.
- golang-migrate runs the migrations (ADR 0004). `ErrInvalidMigration`,
  `ErrUnknownVersion` and `ErrChangedMigration` of package `postgres` are
  gone. The version is now in the table `reference_csms.migration`, not in
  `reference_csms.schema_migration`: drop the schema of a database made by
  an earlier version. After a failed migration the program refuses to start
  until an operator repairs the version: see "Migrations" in the README.
- `charging.Sessions.SetLimit` and the port `chargingapi.Sessions` return an
  error: the station did not report the limit in `TxCtrlr.SupportedLimits`.

### Features

- ISO 15118 for the stations of OCPP 2.0.1: the certificateStatus of a contract
  certificate (C07), the V2G certificates of the stations (`renewal.V2G201`),
  the contract certificates for an EV (M01 and M02), the OCSP status of a
  certificate (M06), and a charging profile for the needs of an EV (K15 to K17).
- The operator commands send the smart charging messages of OCPP 2.0.1 too:
  ClearChargingProfile, GetChargingProfiles, GetCompositeSchedule and
  SetChargingProfile.
- Add the program `cmd/reference-csms-load`: it creates many stations in the
  engine and their cards in the token table, from the list that `vevse fleet
  list --output json` of virtual-evse writes.
- Every profile of OCPP 2.1. The Decider gives the answers for transaction
  limits (E16), prepaid cards (C17), payments (C18 to C25), tariffs (I08),
  charging needs and dynamic profiles (K15 to K20 and K28), contract
  certificates (C07, M01, M02 and M06), event streams (N11) and bidirectional
  charging (Q01 and Q02). The new packages `charging`, `payment` and `contract`
  hold them.
- The token API takes `balance`, `tariff` and `energyTransfer`.
- The new packages `chargingapi` and `paymentapi` add routes to the HTTP API:
  the limit of a transaction, the charging profiles switch, the call of a
  payment terminal, the page behind a QR code and the receipts.
- `renewal.NewV2G`, `renewal.V2G21` and `renewal.V2G20For21` renew the V2G
  certificates of the stations, also the ones of ISO 15118-20, with
  the new settings `OCPP_V2G_CA_CERT_FILE` and `OCPP_V2G_CA_KEY_FILE`.
  `OCPP_PUBLIC_URL` and `OCPP_WEB_PAYMENT_SECRET` are new too.
- The HTTP API reads a body of up to 64 KiB. It refuses the number of an
  enumeration value, which the spec does not have.
- The terminal UI shows each CALL that the engine refused, with the errorCode
  and the rule (the event `CallRefused` of OCPP 1.6).
- OCPP 2.1. The new package `decider/ocpp21` serves its Decider API,
  `commandapi` sends its operations, `cost` gives the total cost of its
  transactions, and `renewal` renews the certificates of its stations. The
  certificate goes back with the requestId of the request (A02.FR.25).
- A station of OCPP 2.0.1 gets the running cost of a transaction with each
  meter reading (I02.FR.01), and the final cost when the transaction ends
  (I03.FR.02). The new package `cost` gives it, with the price
  in `OCPP_PRICE_PER_KWH`.
- `commandapi` answers 409 when the engine does not send a command because the
  station is not accepted (OCPP 2.0.1, B02.FR.05 and B03.FR.03).
- `commandapi` sends a list that is longer than the `ItemsPerMessage` of a
  Charging Station of OCPP 2.0.1 as several requests (N06.FR.04). Commands to one
  station run one after the other.
- The certificates of Charging Stations of OCPP 2.0.1 are renewed too (use cases
  A02 and A03).
- OCPP 2.0.1. The new package `decider/ocpp201` serves its Decider API next to
  the one of OCPP 1.6, and `commandapi` sends its operations to a station
  whose last connection used it.
- The operator sets the answer that a station gets when it boots, with
  `/stations/{id}/boot-notification` (new packages `boot` and `bootapi`).
- A token can have a group: parentIdTag in OCPP 1.6, groupIdToken in OCPP
  2.0.1.
- Certificate renewal (OCPP 1.6 Security Whitepaper, use cases A02 and A03).
  The new package `renewal` checks the Certificate Signing Request of a Charge
  Point, signs it with a test Certificate Authority and sends the certificate.
  `OCPP_STATION_CA_CERT_FILE` and `OCPP_STATION_CA_KEY_FILE` name the files of
  the authority (ADR 0005). Without them every request is Rejected.
- Package `commandapi` and the terminal UI: the operator can send
  CertificateSigned and ExtendedTriggerMessage, so every operation of the
  Command API is there.
- Package `commandapi`: the operator can send the operations of the Smart
  Charging profile: ClearChargingProfile, GetCompositeSchedule and
  SetChargingProfile. The terminal UI has them in its command window, which can
  now leave an optional enumeration out.
- Package `commandapi`: the operator can send the operations of the OCPP 1.6
  Security Whitepaper: DeleteCertificate, GetInstalledCertificateIds, GetLog,
  InstallCertificate and SignedUpdateFirmware. The terminal UI has them in its
  command window, and shows SecurityEventNotification, LogStatusNotification
  and SignedFirmwareStatusNotification.
- Package `commandapi`: the operator can send CancelReservation,
  GetDiagnostics, GetLocalListVersion, ReserveNow, SendLocalList,
  TriggerMessage and UpdateFirmware too.
- Add the token table: `token.ID`, `token.Status` (Accepted, Blocked,
  Expired, Invalid), `token.Token`, the `token.Store` port and
  `token.MemoryStore`. IDs are printable ASCII and case insensitive, as
  idTag and idToken are.
- Add `decider.Decider`, which answers the authorization of an idTag or
  idToken from the token table, and `decider.ErrUnknownToken`.
- Add the PostgreSQL 19 store in the schema `reference_csms`:
  `postgres.Migrate` and `postgres.TokenStore`, with the SQL in
  `postgres/queries` and `postgres/migrations` and the Go code that sqlc
  writes in `postgres/gen`.
- Add the program `cmd/reference-csms` (settings `OCPP_DATABASE_URL` and
  `OCPP_LOG_LEVEL`) and its Dockerfile.
- Add the token API, package `tokenapi`: `GET /tokens`, and `GET`, `PUT`
  and `DELETE` on `/tokens/{id}`, in JSON. The program serves it on the
  new setting `OCPP_OPERATOR_API_LISTEN_ADDRESS` (default `:8081`). An
  operator, or a test rig, provisions the tokens through it before a driver
  charges.
- Add the OCPP 1.6 Decider service, package `decider/ocpp16`: `Server`
  implements the DeciderService of `ocppapi`. BootNotification is Accepted
  with `HeartbeatInterval` (60 s); Authorize, StartTransaction and
  StopTransaction answer the idTagInfo of the idTag from the token table
  (Invalid when the table has no such token); DataTransfer answers
  UnknownVendorId. A failing token table answers the gRPC code
  Unavailable, so the engine sends its fallback. The program serves it over
  gRPC on the new setting `OCPP_DECIDER_LISTEN_ADDRESS` (default `:8082`).
- Add the operator commands, package `commandapi`:
  `POST /stations/{id}/commands/{action}` takes the spec's `.req` payload
  of one of the nine Core operations the Central System sends, sends it
  through the engine's OCPP 1.6 Command API, and answers the station's
  `.conf` payload. The program serves it beside the token API, on one
  operator API (`OCPP_OPERATOR_API_LISTEN_ADDRESS`), and reaches
  the engine on the new setting `OCPP_ENGINE_API_ADDRESS` (default
  `localhost:8080`).
- Add package `fleet`: `Fleet` rebuilds the state of the Charge Points from
  the events of the OCPP 1.6 Events API (connection, connectors, open
  transactions, meter values), and `Log` keeps the last events, drops the
  repeated ones and rebuilds an earlier state. The terminal UI of ADR 0003
  shows it.

### Bug Fixes

- OCPP 2.1: a station gets only the transaction limits that it reported in
  `TxCtrlr.SupportedLimits` (E16.FR.12): from the operator, a prepaid card and a
  payment. Read that variable with GetVariables first. `PUT
  /stations/{id}/transaction-limit` answers 409 for another limit.
- The tests of the terminal program pass in every time zone. Three of them
  passed in UTC only.

### Documentation

- Each package has a README with its overview, its examples if it has any, and an
  index. `make readmes` writes them from the Go doc comments, and CI checks
  them.
- New examples for `chargingapi` and `paymentapi`, and a "Getting started"
  section for `postgres`. Package `postgres/gen` has a package comment.
- ADR 0003: the terminal UI is a second program, `cmd/reference-csms-tui`,
  built with the Charm libraries. The server does not change.
- Add the program `cmd/reference-csms-tui`, a terminal UI for the engine
  (setting `OCPP_ENGINE_API_ADDRESS`). Its Fleet screen shows the Charge
  Points, their connectors, the power of the fleet and the newest events. It
  follows the engine's Events API and goes on after the last event when the
  stream breaks. Its Station screen shows one Charge Point: its
  BootNotification, the open transaction, a graph of the meter values and the
  status history of each connector. Its Conversation screen draws the
  messages as a sequence diagram, with every field of the selected message
  and what the spec says about it. Its command window sends an operation to a
  Charge Point through the HTTP API (setting `OCPP_OPERATOR_API_ADDRESS`),
  with a form for each operation of the Command API. Its Tokens screen
  changes the token table through the same API, and accepts the idTag of a
  refused transaction with one key. The screens also show the progress of
  diagnostics uploads and firmware updates. A replay takes every screen back
  in time and plays on from there.

### Build System

- Use ocppapi v0.4.0 and testkit v0.1.0.
- CI and the Weekly workflow run the tests on the latest stable Go only. The
  other CI jobs still compile the module with the minimum version in `go.mod`.
- CI runs the short checks in one job. The Weekly workflow runs on Sundays and on
  `release/` branches, not on each merge to `main`. The Dependency Review
  workflow is removed; `govulncheck` still checks each pull request.
- Add bats tests of the release scripts (`scripts/*.bats`, from the shared
  template), the `make test-scripts` target and the CI job "Script tests",
  which the required checks now include.
- Add the shared tooling of the evcore Go repositories: CI (lint, tests with
  the race detector, API diff), Makefile, release script, docs layout,
  AGENTS.md and the license files.
- Restore the Dependency Review workflow: it checks the dependencies a pull
  request adds or changes, now that the dependency graph is on.
- Dependabot also checks the base images in the `Dockerfile`.
- Adopt the testing policy in [docs/testing.md](docs/testing.md): each test
  file has one level (unit, functional or integration) set by its name and
  build constraint. The PostgreSQL tests become integration tests on
  PostgreSQL 19 in Testcontainers, through `testdb` of
  `github.com/evcorehq/testkit` (ADR 0001), each on its own database; the
  `postgres` build tag, `make test-postgres` and the "PostgreSQL 19 tests"
  CI job are gone. CI runs every level under `-race` and holds each package
  to 70% coverage (`cmd/*` 50%). New `make` targets: `check`, `test-unit`,
  `test-functional`, `test-integration`, `test-coverage-html`,
  `lint-levels`; `make test-all` is gone.
  ([#6](https://github.com/evcorehq/reference-csms/pull/6))
- `scripts/annotate-go-diagnostics.sh` also works with bash 3.2, the version of
  macOS. Its tests failed there, so `scripts/release.sh` stopped before the tag.
  ([#36](https://github.com/evcorehq/reference-csms/pull/36))
- Dependabot looks for new versions on the first day of every other month, at
  00:00 UTC, and no longer every Monday.
  ([#42](https://github.com/evcorehq/reference-csms/pull/42))
