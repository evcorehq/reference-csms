# specjson

```go
import "github.com/evcorehq/reference-csms/internal/specjson"
```

Only this module can import this package.

Package specjson converts between the JSON payload that the OCPP spec writes and
the messages of the engine's APIs.

## Reference

| Name | What it is |
| --- | --- |
| [`CheckLimit`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/specjson#CheckLimit) | CheckLimit returns ErrInvalidLimit when limit has no part, or a part out of its range (TransactionLimitType). |
| [`Convert`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/specjson#Convert) | Convert writes from, a message or data type of one OCPP version, into target, the same one of another version. |
| [`Read`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/specjson#Read) | Read decodes body, a payload or a data type as the spec writes it, into message. |
| [`Write`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/specjson#Write) | Write encodes message as the spec writes its payload. |
| [`ErrInvalidLimit`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/specjson#ErrInvalidLimit) | ErrInvalidLimit is returned by CheckLimit. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/specjson).
This package is part of [`reference-csms`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
