# postgres

```go
import "github.com/evcorehq/reference-csms/postgres"
```

Package postgres keeps the data of the reference CSMS in PostgreSQL 19 or later.

Every table lives in the PostgreSQL schema reference_csms, so the reference CSMS
can share a database with the engine, whose pieces keep their own schemas.

[Migrate] creates and updates the tables. It runs the embedded migrations (files
NNNN_name.up.sql) in version order, each once, with golang-migrate, and keeps
the version in reference_csms.migration. [TokenStore] is the [token.Store] on
the table reference_csms.token, and [BootStore] is the [boot.Store] on the table
reference_csms.boot_answer.

The package reference also explains:

- [Getting started](https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres#hdr-Getting_started)
- [The SQL](https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres#hdr-The_SQL)

## Reference

| Name | What it is |
| --- | --- |
| [`Migrate`](https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres#Migrate) | Migrate brings the schema reference_csms of db up to date with golang-migrate. |
| [`BootStore`](https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres#BootStore) | BootStore is the boot.Store on the table boot_answer. |
| [`NewBootStore`](https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres#NewBootStore) | NewBootStore returns a BootStore on conn. |
| [`TokenStore`](https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres#TokenStore) | TokenStore is the token.Store on the token table. |
| [`NewTokenStore`](https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres#NewTokenStore) | NewTokenStore returns a TokenStore on conn. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[BootStore]: https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres#BootStore
[Migrate]: https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres#Migrate
[TokenStore]: https://pkg.go.dev/github.com/evcorehq/reference-csms/postgres#TokenStore
[boot.Store]: https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#Store
[token.Store]: https://pkg.go.dev/github.com/evcorehq/reference-csms/token#Store
