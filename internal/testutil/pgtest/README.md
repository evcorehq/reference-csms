# pgtest

```go
import "github.com/evcorehq/reference-csms/internal/testutil/pgtest"
```

Only this module can import this package.

Package pgtest helps the integration tests that need a database URL rather than
a connection, such as the tests of the program, which reads its database from
OCPP_DATABASE_URL.

The tests get their database from testdb.Pool of
github.com/evcorehq/testkit/testdb: a PostgreSQL 19 database of their own, in a
container (docs/testing.md section 5).

## Reference

| Name | What it is |
| --- | --- |
| [`URL`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/testutil/pgtest#URL) | URL returns the URL of the database that db is connected to, with the user and password of the connection. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/testutil/pgtest).
This package is part of [`reference-csms`](../../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
