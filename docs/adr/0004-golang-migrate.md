# 0004. golang-migrate runs the migrations

- Status: Accepted
- Date: 2026-12-25

## Context

The reference CSMS ran its SQL migrations with a copy of the core's runner.
[ADR 0002](0002-home-of-the-migration-runner.md) proposed a module of our
own, `github.com/evcorehq/migrate`, to share one runner. The standard library
has no migration tool.

## Decision

Alexis Sánchez decided on 2026-12-25 that
[golang-migrate](https://github.com/golang-migrate/migrate) runs the
migrations, here and in the core (ADR 0031 in evcorehq/ocpp). The module
proposed in ADR 0002 is not needed.

- The files stay plain SQL named `NNNN_name.up.sql`, embedded in the program
  and run on start. sqlc reads the same files.
- `postgres.Migrate` creates the schema `reference_csms` and keeps the version
  in the table `reference_csms.migration`.
- `Migrate` gives golang-migrate a database handle of its own, because
  golang-migrate closes the handle it gets.
- No down migrations. A change is undone with a new migration.

## Consequences

- The runner is a known tool, and we maintain less code. The program gains two
  modules: golang-migrate and `jackc/pgerrcode`.
- `Migrate` needs a handle of the pgx driver.
- golang-migrate marks a version as dirty while its migration runs. After a
  failed or interrupted migration the program refuses to start until an operator
  checks the database and sets the version (README, "Migrations"). The old
  runner tried again on the next start.
- golang-migrate does not notice a gap, a renamed file or a file with a wrong
  name. A test in `postgres` compares the files with a fixed list.
- There is no carry-over from the old table. The reference CSMS has no release
  yet, so the schema of a database made by the old runner is dropped.
