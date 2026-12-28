# boot

```go
import "github.com/evcorehq/reference-csms/boot"
```

Package boot keeps the answer that the operator wants a station to get when it
boots: the registration status and the interval of the BootNotification
response, in every OCPP version.

A station without an answer of its own is Accepted with the [Default] interval.
The engine asks the CSMS only about a station that it knows, so the CSMS needs
no list of its stations.

An operator sets Pending to hold a station while its configuration is checked or
changed, and Rejected to refuse it (OCPP 1.6 section 4.2; OCPP 2.0.1 Part 2, use
cases B02 and B03).

## Example

```go
const wait = 300

ctx := context.Background()

var answers boot.MemoryStore

hold, err := boot.NewAnswer("Pending", wait)
if err != nil {
    fmt.Println(err)

    return
}

_ = answers.Put(ctx, "CS001", hold)

first, _ := answers.Get(ctx, "cs001")
other, _ := answers.Get(ctx, "CS002")

fmt.Println(first.Status, first.Interval)
fmt.Println(other.Status, other.Interval)
```

Output:

```text
Pending 300
Accepted 60
```

## Reference

| Name | What it is |
| --- | --- |
| [`Answer`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#Answer) | Answer is what a station gets when it boots. |
| [`Default`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#Default) | Default returns the Answer of a station that has none of its own: Accepted, with a heartbeat interval of 60 seconds. |
| [`NewAnswer`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#NewAnswer) | NewAnswer returns the Answer with status and interval, or an error that wraps ErrInvalidStatus or ErrInvalidInterval. |
| [`MemoryStore`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#MemoryStore) | MemoryStore is a Store that keeps the answers in memory. |
| [`Status`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#Status) | Status is the registration status of a station. |
| [`StatusAccepted`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#StatusAccepted) | StatusAccepted: the CSMS accepts the station. |
| [`StatusPending`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#StatusPending) | StatusPending: the CSMS is not ready to accept the station. |
| [`StatusRejected`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#StatusRejected) | StatusRejected: the CSMS does not accept the station. |
| [`Store`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#Store) | Store keeps the answers. |
| [`ErrInvalidStatus`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#ErrInvalidStatus) | ErrInvalidStatus is returned for a Status that no spec defines. |
| [`ErrInvalidInterval`](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#ErrInvalidInterval) | ErrInvalidInterval is returned for a negative interval. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/boot).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Default]: https://pkg.go.dev/github.com/evcorehq/reference-csms/boot#Default
