# tui

```go
import "github.com/evcorehq/reference-csms/internal/tui"
```

Only this module can import this package.

Package tui is the terminal UI of the reference CSMS, built with the Charm
libraries (ADR 0003).

[Model] is a Bubble Tea model. It gets the events of the engine through its
Events API, keeps them in a fleet.Log and draws the screens from that state
alone. So a screen is a function of the events, the time and the keys pressed. A
replay draws them from the first events alone, at a time in the past.

The texts that a Charge Point sends, such as its vendor or an idTag, can hold
any character. Every one goes through \[clean\] before it reaches the terminal,
so a Charge Point cannot send control sequences to it.

## Reference

| Name | What it is |
| --- | --- |
| [`Model`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/tui#Model) | Model is the Bubble Tea model of the TUI. |
| [`NewModel`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/tui#NewModel) | NewModel returns the model that shows the events of stream and sends commands through operator. |
| [`Operator`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/tui#Operator) | Operator is a client of the HTTP API of the reference CSMS. |
| [`NewOperator`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/tui#NewOperator) | NewOperator returns a client of the API at address, as host:port. |
| [`Stream`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/tui#Stream) | Stream follows the engine's Events API. |
| [`NewStream`](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/tui#NewStream) | NewStream returns a Stream that reads from client. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/tui).
This package is part of [`reference-csms`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Model]: https://pkg.go.dev/github.com/evcorehq/reference-csms/internal/tui#Model
