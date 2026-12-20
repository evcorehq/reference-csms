# 0001. testcontainers-go for integration tests

- Status: Accepted
- Date: 2026-12-20

## Context

The standard library comes first: an outside module comes in only with a
recorded decision ([AGENTS.md](../../AGENTS.md), "Standard library first").
The testing policy ([docs/testing.md](../testing.md)) proves every rule
that PostgreSQL enforces against PostgreSQL 19: migrations, constraints,
sqlc queries. Until now these tests carried the `postgres` build tag, read
`OCPP_DATABASE_URL`, and ran on a server that CI started as a service: a
plain `go test ./...` left them out, and a developer had to start
PostgreSQL first.

Alexis Sánchez decided on 2026-12-20 that integration tests start
PostgreSQL 19 with testcontainers-go, through
`github.com/evcorehq/testkit/testdb`. The engine records the same decision
in its ADR 0029.

## Decision

Integration tests (`*_integration_test.go`) get their database from
`testdb.Pool(t)`. `testdb` starts one PostgreSQL 19 container per test
package with
[testcontainers-go](https://github.com/testcontainers/testcontainers-go),
migrates a template database with `postgres.Migrate`, the function the
program runs on start, and gives each test its own clone of the template,
dropped when the test ends.

- testcontainers-go is the one third-party test dependency allowed. It
  comes in only through `github.com/evcorehq/testkit`, a first-party module,
  and only in test files and in `internal/testutil`; no package of the
  program imports it.
- `depguard` allows `github.com/evcorehq/testkit`. Tests still use
  `testing` only: no assertion or mocking library.
- The `postgres` build tag, the `OCPP_DATABASE_URL` test setting, the
  `make test-postgres` target and the "PostgreSQL 19 tests" CI job are
  removed.

## Consequences

- Plain `go test ./...` runs the integration tests wherever Docker runs,
  and skips them where it does not. `TESTDB_REQUIRE_DOCKER=1`, set by
  `make test-integration`, `make test-coverage` and CI, makes them fail
  instead.
- Tests never share rows, so they run in parallel.
- `go.mod` lists testkit and, as indirect requirements, testcontainers-go
  and its Docker client. They are compiled into test binaries only.
- The image tag lives in one place, the `Image` constant of `testdb`.
