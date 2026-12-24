# 0002. Home of the migration runner

- Status: Superseded by [0004](0004-golang-migrate.md)
- Date: 2026-12-21

## Context

The reference CSMS runs plain SQL migrations on start with its own runner,
`postgres.Migrate`. It is a copy of the shape of the core's runner,
`github.com/evcorehq/ocpp/migrate` (ADR 0020 in evcorehq/ocpp). Follow-up 1
of the M1 brief asks to drop the copy and import the core's package, or to
propose where the runner lives if that pulls in too much.

Facts, checked on 2026-12-21:

1. `github.com/evcorehq/ocpp/migrate` imports only the standard library.
   It records each migration by source, version and name in the table
   `schema_migration` of the first schema in the search path. It holds one
   advisory lock for the whole run.
2. Importing it means requiring the module `github.com/evcorehq/ocpp`, the
   engine. Its requirements grow with M1: the gRPC APIs, the version
   engines and `ocpp-gateway/queue` (track 8). With module graph pruning,
   `go.mod` lists only what the build needs, but `go.sum` and the set of
   modules to download grow with the engine.
3. The reference CSMS is a consumer of the engine. It talks to the engine
   only through the APIs in `evcorehq/ocppapi` (plan, section "Repositories
   and modules"; M1 brief, track 10). Requiring the engine module breaks
   that line for a helper of 400 lines.
4. `evcorehq/ocpp-gateway` needs the same runner for the queue tables.
   The core requires `ocpp-gateway` for its `queue` package, so a gateway
   that requires the core makes the two modules require each other (ocpp-gateway
   PR 12). Go allows that, since no package import cycle forms, but each
   repository then pins the other by pseudo-version: every change needs two
   rounds of pull requests, and the gateway pulls in the engine's modules
   (fact 2).
5. The two runners differ in where they record:
   `reference_csms.schema_migration (version, name)` here, and
   `schema_migration (source, version, name)` in the search path there.
   The core's runner needs no change to serve the reference CSMS: a
   connection with `search_path=reference_csms` puts its record table in
   the schema of the reference CSMS.

## Decision

Proposal: the runner moves to a module of its own,
`github.com/evcorehq/migrate`, in its own repository, with the API of
`github.com/evcorehq/ocpp/migrate` as it is today (`Source`, `Read`, `Run`
and the three errors). It imports only the standard library.

- `evcorehq/ocpp`, `evcorehq/ocpp-gateway` and this repository import it.
  The core keeps one call to `migrate.Run` with the sources of every piece.
- The reference CSMS calls `migrate.Run(ctx, db, migrate.Source{Name:
  "reference_csms", FS: migrations})` on a connection whose search path is
  `reference_csms`, and drops `postgres.Migrate` and its tests. Its record
  table becomes `reference_csms.schema_migration (source, version, name)`.
- Until the repository exists, this repository keeps its copy. Nothing
  changes in code in this pull request.

This fits Alexis's rule of 2026-12-20 that every piece of the engine is
usable on its own by any project: a migration runner for plain SQL files is
such a piece.

Alternatives:

- Import `github.com/evcorehq/ocpp/migrate` as it is: no new repository,
  but facts 2, 3 and 4 hold. Rejected.
- A nested module `github.com/evcorehq/ocpp/migrate` with its own `go.mod`
  in the engine repository: no cycle and no engine graph, and no new
  repository. Its tags need the prefix `migrate/` (`migrate/v0.1.0`), and
  its CI and release run apart from the engine's. A fair second choice if a
  new repository is not wanted.
- `evcorehq/testkit` or `evcorehq/ocppcore`: wrong scope. testkit holds test
  tools only; ocppcore holds the OCPP-J session mechanics only.

## Consequences

- One runner, one record format, one set of tests, in every repository.
- A new repository needs Alexis: he creates `evcorehq/migrate`, or picks
  the nested module.
- The switch changes stored data of the reference CSMS: the record table
  gains the column `source`. The reference CSMS has no release and no
  deployed database, so the switch adds no data migration. A database made
  by the old runner is dropped and made again.
- The gateway can then run the migrations of its queue tables itself, and
  ocpp-gateway PR 12 needs no "wait for the core" rule.
