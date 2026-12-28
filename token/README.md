# token

```go
import "github.com/evcorehq/reference-csms/token"
```

Package token holds the token table of the reference CSMS.

A driver presents an identifier at a Charging Station: an RFID card, a key fob,
an app or a contract. OCPP 1.6 calls it idTag; OCPP 2.0.1 and 2.1 call it
idToken. The station sends it to the CSMS in Authorize, StartTransaction or
TransactionEvent, and the CSMS answers with an authorization status. The engine
never stores these identifiers: deciding who may charge is a business answer,
and business answers belong to the CSMS. This package is where the reference
CSMS keeps them.

A [Token] pairs an [ID] with the [Status] that the operator gives it. A [Store]
keeps the tokens. [MemoryStore] is the in-memory Store for tests and small
setups; the postgres package holds the PostgreSQL one.

The package is version neutral. It stores only the statuses that every OCPP
version defines with the same meaning, and it never builds an OCPP message: the
Decider adapter of each version does that.

## Example

```go
_, err := token.NewStatus("ConcurrentTx")
fmt.Println(err)
```

Output:

```text
token: invalid status: "ConcurrentTx"
```

## Reference

| Name | What it is |
| --- | --- |
| [`CheckBalance`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#CheckBalance) | CheckBalance returns ErrInvalidBalance when text is neither empty nor a decimal with at most 12 digits before the point and 6 after it. |
| [`Account`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#Account) | Account is what the CSMS knows about the driver of a token. |
| [`ID`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#ID) | ID is the identifier a driver presents: idTag in OCPP 1.6, idToken in OCPP 2.0.1 and 2.1. |
| [`NewID`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#NewID) | NewID returns text as an ID. |
| [`MemoryStore`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#MemoryStore) | MemoryStore is a Store that keeps the tokens in memory. |
| [`Status`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#Status) | Status is the authorization status the operator gives a token. |
| [`NewStatus`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#NewStatus) | NewStatus returns text as a Status. |
| [`StatusAccepted`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#StatusAccepted) | StatusAccepted: the identifier is allowed for charging. |
| [`StatusBlocked`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#StatusBlocked) | StatusBlocked: the identifier has been blocked. |
| [`StatusExpired`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#StatusExpired) | StatusExpired: the identifier has expired. |
| [`StatusInvalid`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#StatusInvalid) | StatusInvalid: the identifier is unknown or not valid. |
| [`Store`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#Store) | Store keeps the token table. |
| [`Token`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#Token) | Token is one row of the token table. |
| [`MaxIDLength`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#MaxIDLength) | MaxIDLength is the longest ID the token table accepts, in characters. |
| [`ErrEmptyID`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#ErrEmptyID) | ErrEmptyID is returned for an empty ID. |
| [`ErrIDTooLong`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#ErrIDTooLong) | ErrIDTooLong is returned for an ID longer than MaxIDLength. |
| [`ErrIDNotPrintableASCII`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#ErrIDNotPrintableASCII) | ErrIDNotPrintableASCII is returned for an ID with a character outside printable ASCII. |
| [`ErrInvalidStatus`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#ErrInvalidStatus) | ErrInvalidStatus is returned for a Status the token table does not store. |
| [`ErrInvalidBalance`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#ErrInvalidBalance) | ErrInvalidBalance is returned for a balance that is no decimal. |
| [`ErrNotFound`](https://pkg.go.dev/github.com/evcorehq/reference-csms/token#ErrNotFound) | ErrNotFound is returned by a Store when no token has the given ID. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/token).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[ID]: https://pkg.go.dev/github.com/evcorehq/reference-csms/token#ID
[MemoryStore]: https://pkg.go.dev/github.com/evcorehq/reference-csms/token#MemoryStore
[Status]: https://pkg.go.dev/github.com/evcorehq/reference-csms/token#Status
[Store]: https://pkg.go.dev/github.com/evcorehq/reference-csms/token#Store
[Token]: https://pkg.go.dev/github.com/evcorehq/reference-csms/token#Token
