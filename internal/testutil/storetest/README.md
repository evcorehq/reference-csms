# storetest

```go
import "github.com/evcorehq/reference-csms/internal/testutil/storetest"
```

Only this module can import this package.

Package storetest checks that a token.Store keeps the rules of the token.Store
interface. Each Store implementation runs [Run] in its tests.

## Reference

| Name | What it is |
| --- | --- |
| [`Run`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/testutil/storetest#Run) | Run checks store, which must be empty. |
| [`RunBoot`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/testutil/storetest#RunBoot) | RunBoot checks that store, which must be empty, keeps the rules of the boot.Store interface. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/testutil/storetest).
This package is part of [`reference-csms`](../../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Run]: https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/testutil/storetest#Run
