# decider

```go
import "github.com/evcorehq/reference-csms/decider"
```

Package decider holds the Decider of the reference CSMS.

The engine asks its CSMS for every business answer through the Decider API: may
this identifier charge, how does the CSMS answer this BootNotification. The
engine itself decides nothing that the spec leaves to the CSMS; when no Decider
answers in time, it sends the fallback the spec defines for that message.

This package is the logic behind the reference CSMS's Decider. Today it answers
two questions: the authorization of an identifier, from the token table of
package token, and what a station gets when it boots, from package boot. It
knows no wire format: the gRPC adapter of each OCPP version, built on the
Decider API of github.com/evcorehq/ocppapi, calls it and turns its answer into
that version's message. Package
github.com/evcorehq/reference-csms/decider/ocpp16 is the adapter of OCPP 1.6,
package github.com/evcorehq/reference-csms/decider/ocpp201 the one of OCPP
2.0.1, and package github.com/evcorehq/reference-csms/decider/ocpp21 the one of
OCPP 2.1.

## Example

```go
ctx := context.Background()

var tokens token.MemoryStore

_ = tokens.Put(ctx, token.Token{
    ID:      "CARD-1",
    Status:  token.StatusBlocked,
    GroupID: "",
    Account: token.Account{},
})

d := decider.New(&tokens, new(boot.MemoryStore))

found, err := d.Authorize(ctx, "CARD-1")
fmt.Println(found.Status, err)

_, err = d.Authorize(ctx, "CARD-2")
fmt.Println(errors.Is(err, decider.ErrUnknownToken))
```

Output:

```text
Blocked <nil>
true
```

## Reference

| Name | What it is |
| --- | --- |
| [`Decider`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider#Decider) | Decider gives the business answers of the reference CSMS. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider#New) | New returns a Decider that reads the token table from tokens and the boot answers from boots. |
| [`ErrUnknownToken`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider#ErrUnknownToken) | ErrUnknownToken is returned by Decider.Authorize when the token table has no token with the given ID. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
