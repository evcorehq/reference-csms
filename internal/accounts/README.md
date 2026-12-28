# accounts

```go
import "github.com/evcorehq/reference-csms/internal/accounts"
```

Only this module can import this package.

Package accounts reads the account of a token for the messages of OCPP 2.1.

The token API stores the tariff of a driver as the JSON of the spec, and the
energy transfers as a list with commas. [Read] checks them and returns the types
of ocppapi, which the Decider sends in its AuthorizeResponse.

## Reference

| Name | What it is |
| --- | --- |
| [`Driver`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/accounts#Driver) | Driver holds the part of an AuthorizeResponse that comes from the account. |
| [`Read`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/accounts#Read) | Read returns the tariff and the energy transfers of account. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/accounts).
This package is part of [`reference-csms`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Read]: https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/accounts#Read
