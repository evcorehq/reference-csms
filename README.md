# reference-csms

[![CI](https://github.com/evcorehq/reference-csms/actions/workflows/ci.yml/badge.svg)](https://github.com/evcorehq/reference-csms/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/reference-csms.svg)](https://pkg.go.dev/github.com/evcorehq/reference-csms)
[![Go version](https://img.shields.io/github/go-mod/go-version/evcorehq/reference-csms?logo=go)](#requirements)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`reference-csms` is a small CSMS on top of the evcore OCPP engine: a
Decider with a token table, a token API and operator commands.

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
| Keep the token table in PostgreSQL 19 | Speak OCPP-J or hold a station socket: that is [`ocpp-gateway`](https://github.com/evcorehq/ocpp-gateway) |
| Answer the Decider calls of the engine: may this idTag or idToken charge | Store stations, their credentials or their protocol state: that is the engine, [`ocpp`](https://github.com/evcorehq/ocpp) |
| Offer a token API to add, change, list and remove tokens | Apply an OCPP rule: each rule lives in the types, messages or OCPP-J library of its version |
| Send operator commands to stations through the engine's Command API | Carry code that exists only for tests: test control lives in [`ocpp-conformance`](https://github.com/evcorehq/ocpp-conformance) |

`reference-csms` is one piece of the evcore OCPP engine. Every piece can be
used alone, by any project.

## Requirements

- Go 1.26 or later.

## Usage

The program `cmd/reference-csms` and its container image come in the next
change. Until then this repository holds the tooling only.

## Dependencies

The standard library comes first. This module uses only these outside
modules:

| Module | Why |
| --- | --- |
| none yet | |

## Documentation

- [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms): the API
  reference and the runnable examples.
- [docs/](docs/README.md): design notes and architecture decision records.
- [AGENTS.md](AGENTS.md): the commands and rules for people and coding
  agents who change this repository.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). By opening a pull request you accept
the [Contributor License Agreement](CLA.md).

## License

[MIT](LICENSE), copyright Alexis Sánchez.
