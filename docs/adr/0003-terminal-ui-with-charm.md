# 0003. A terminal UI with the Charm libraries

- Status: Accepted
- Date: 2026-12-25

## Context

The reference CSMS shows that the APIs of `ocppapi` are enough to build a
CSMS on the engine. Today it has no user interface: an operator uses `curl`,
and nobody sees what the stations do. The Events API of OCPP 1.6 carries
what they report, and no program uses it yet.

Two rules limit the choice:

- The conformance rig runs `reference-csms` without a terminal. The server
  and its container image must not change for a user interface.
- The standard library comes first ([AGENTS.md](../../AGENTS.md)). It has no
  package to draw a terminal interface or to read keys from one.

Alexis Sánchez decided on 2026-12-25 that this repository uses the
[Charm](https://charm.land/) libraries for its terminal UI.

## Decision

The terminal UI (TUI) is a second program, `cmd/reference-csms-tui`, in this
repository. It is a client, like any other:

- It reads the stations from the engine's Events API and rebuilds their
  state in memory. It stores nothing.
- It sends the operator commands and changes the tokens through the HTTP API
  of `reference-csms`.

It uses the Charm libraries wherever one fits:

| Module | Use |
| --- | --- |
| `charm.land/bubbletea/v2` | The program: events, keys, screens |
| `charm.land/lipgloss/v2` | Layout, borders and colors |
| `charm.land/bubbles/v2` | Tables, scrolling, search, key help |
| `charm.land/huh/v2` | The command and token forms |
| `charm.land/glamour/v2` | The spec quotes, from Markdown |
| `github.com/charmbracelet/harmonica` | Smooth motion |

VHS records the demo of the README. It is a tool, not a module in `go.mod`.

This is an exception to the standard-library-first rule, with these limits:

- Only `cmd/reference-csms-tui` and the packages of its screens import
  Charm. The server imports none of them.
- The state of the stations is a package of its own, without Charm, so
  another client can use it.
- The pull request that first imports a module adds it to `depguard` in
  `golangci.yml` and to the "Dependencies" table of the README.

The alternatives were `tcell`, and the standard library with
`golang.org/x/term`. With both, this repository would hold its own layout
and input components.

## Consequences

- A screen is a function of the state, so a test compares it as text, with
  `testing` alone.
- `go.mod` grows by about 35 indirect modules. One of them,
  `github.com/charmbracelet/ultraviolet`, has no tagged release. The server
  binary contains none of them.
- Charm has no graph component. The graphs are code of this repository.
- The TUI shows only what the Events API carries. Heartbeat and Authorize
  are not events, and the commands of other clients are not reported.
- The TUI shows real stations once the engine serves the Events API.
