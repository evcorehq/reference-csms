# AGENTS.md

This file is for people and coding agents who change `reference-csms`. It lists
the tools you need, the commands to run and the rules of the project.
[CONTRIBUTING.md](CONTRIBUTING.md) explains the pull request process.

## What this repository is

`reference-csms` is a small CSMS on top of the evcore OCPP engine: a
Decider with a token table, a token API and operator commands.

It is a CSMS, not a piece of the engine. It gives the business answers
that the engine leaves to its CSMS, and nothing else:

- It talks to the engine only through the APIs of
  [`ocppapi`](https://github.com/evcorehq/ocppapi): the Decider API (the
  engine calls it), the Command API (it calls the engine). It imports no
  other evcorehq piece and no OCPP primitive library. If a feature needs
  more than `ocppapi` offers, the API is missing something: change
  `ocppapi`, not this repository.
- OCPP-J, the station sockets and every OCPP rule belong to the engine and
  its libraries. Do not parse or build an OCPP message here.
- Stations, their credentials and their protocol state belong to the
  engine, in [`ocpp`](https://github.com/evcorehq/ocpp). Do not store them
  here.
- Test control (preparing data, triggering commands for a test) belongs to
  the control adapters in
  [`ocpp-conformance`](https://github.com/evcorehq/ocpp-conformance). This
  repository holds no code that exists only for tests.

## Terminology

The code uses the words of the OCPP spec. Reading the code should feel like
reading the spec.

| Spec term | Meaning |
| --- | --- |
| CSMS | Charging Station Management System: the system that manages the stations and gives the business answers |
| Charging Station | The physical system where an EV is charged |
| idTag | OCPP 1.6: the identifier a driver presents (CiString20Type, case insensitive) |
| idToken | OCPP 2.0.1 and 2.1: the identifier a driver presents (IdTokenType, case insensitive) |
| Authorization status | The answer for an idTag or idToken: Accepted, Blocked, Expired, Invalid (and more in 2.x) |
| Decider | The engine's API for business answers. The CSMS serves it; the engine calls it |
| Command API | The engine's API to send a CSMS-initiated message to a station |
| Token table | The table of idTags and idTokens with their authorization status |

## Prerequisites

- Go 1.26 or later (the minimum in `go.mod`).
- `make` and `git`.
- For `make lint`: [golangci-lint](https://golangci-lint.run/) v2.15.0, the
  version CI pins. It runs staticcheck, so staticcheck needs no install of
  its own.
- For `make lint-md`: [Node.js](https://nodejs.org/), for `npx`. The target
  runs markdownlint-cli at the version that CI pins.
- For `make format`: [gci](https://github.com/daixiang0/gci),
  [gofumpt](https://github.com/mvdan/gofumpt),
  [golines](https://github.com/segmentio/golines) and
  [ripgrep](https://github.com/BurntSushi/ripgrep) (`rg`).
- For `make test-postgres`: a PostgreSQL 19 server at `OCPP_DATABASE_URL`.

`make api-diff` and `make release-check` download their tools with `go run`.

## Commands

The `Makefile` is the same in every Go repository of the engine.

| Command | What it does |
| --- | --- |
| `make build` | Compile every package, and every command under `./cmd` into `bin/` |
| `make test` | Unit tests with the race detector and coverage (target: 100%) |
| `make test-example` | The `Example` functions |
| `make test-postgres` | All tests with the `postgres` build tag, against `OCPP_DATABASE_URL` |
| `make test-fuzz` | Fuzzers in `./tests_fuzz` (build tag `fuzz`), if any |
| `make test-bench` | Benchmarks in `./tests_benchmark` (build tag `bench`), if any |
| `make test-all` | Lint and every test suite, as before a release |
| `make lint` | golangci-lint and go vet with every build tag; go vet also with `GOARCH=386`. It fails on any finding |
| `make lint-md` | markdownlint on every Markdown file. It fails on any finding |
| `make format` | Format the code |
| `make api-diff` | Exported API changes compared with `origin/main` |
| `make release-check` | Exported API changes since the latest release, and the suggested next version |

## Rules

- **Spec first.** Every OCPP rule cites its section, table, requirement id
  or errata item. When the code and the spec differ, the spec wins. The spec
  source is the repository `aasanchez/ocpp.md` (`OCPP16.md`, `OCPP201.md`,
  `OCPP21.md`).
- **Tie-breaker.** When the spec is not conclusive, follow EVerest
  (libocpp) and cite it.
- **Standard library first.** An outside module comes in only when the plan
  lists it. Add it to `depguard` in `golangci.yml` and to the "Dependencies"
  table of the README, with its reason. Logging is `log/slog`. Tests use
  `testing` only: no testify.
- **One way imports.** Pieces import from the low pieces up to the two
  programs. No piece imports `ocpp-gateway` or `evcorehq/ocpp`.
- **Domain code is pure.** Domain packages import only the OCPP primitive
  libraries. They know no SQL, no gRPC, no queue and no websocket. Stores,
  queues and APIs are ports, with adapters in their own sub-packages.
- **Report, do not decide.** A library returns errors. It never panics, logs
  or exits. Only a `main` package under `./cmd` logs and exits.
- **Minimal API.** Export only what a caller needs. Weigh every new exported
  name.
- **Definition of done.** A change updates the tests, examples, godoc,
  `doc.go`, README and a line under `Unreleased` in `CHANGELOG.md`, in the
  same pull request.
- **Open points.** When the plan leaves a point open that changes an API,
  stored data or a certification result, write your reading as "Proposal"
  in the ADR or pull request. Do not settle it alone.
- **Generated code.** Files from sqlc or buf are generated: change the
  `.sql` or `.proto` source and generate them again. Do not edit them by
  hand. Put them in a `gen/` folder, for example `postgres/gen/` or
  `gen/go/`: the coverage profile leaves out every path with `/gen/`, and
  golangci-lint skips generated files.
- **Branches** follow [Conventional Branch](https://conventionalbranch.org/):
  `feature/`, `bugfix/`, `hotfix/`, `release/` or `chore/`, then a short
  description in lower case with hyphens.
- **Commits** follow [Conventional Commits](https://www.conventionalcommits.org/).
  Mark a breaking change with `type!:` or a `BREAKING CHANGE:` footer.
- **No AI attribution** in commits, pull requests, issues, reviews or code
  comments.
- **Plain language** (ISO 24495-1) in docs, godoc and error text: lead with
  the point, short sentences, active voice.
