# ocpp16

```go
import "github.com/evcorehq/reference-csms/decider/ocpp16"
```

Package ocpp16 serves the Decider of the reference CSMS to the engine, on the
OCPP 1.6 Decider API of github.com/evcorehq/ocppapi.

[Server] implements the DeciderService. The engine calls it for the business
answers of the Central System, and the Server gives them:

- BootNotification: the answer that the operator set for the Charge Point, or
  Accepted with a heartbeat interval of 60 seconds (package boot). The engine
  calls the Decider only for a Charge Point it already admitted by its identity
  (ADR 0016 in evcorehq/ocpp).
- Authorize, StartTransaction and StopTransaction: idTagInfo with the status and
  the parentIdTag of the idTag in the token table. An idTag the table does not
  hold is Invalid: OCPP 1.6 has no status Unknown (section 7.2).
- DataTransfer: UnknownVendorId, because the reference CSMS implements no vendor
  extension (section 4.3).
- SignCertificate: Accepted when the [Signer] accepts the request, and Rejected
  otherwise or without a Signer (OCPP 1.6 Security Whitepaper, use cases A02 and
  A03).

When a store fails, the Server answers the call with the gRPC code Unavailable
and never guesses a status. The engine then sends the fallback of ADR 0017:
CALLERROR InternalError, and the Charge Point retries its transaction messages
(section 3.7.1).

## Example

The engine asks the reference CSMS whether an idTag may charge. A program
registers the Server on a grpc.Server with
apidecider.RegisterDeciderServiceServer; here it is called directly.

```go
ctx := context.Background()

var tokens token.MemoryStore

_ = tokens.Put(ctx, token.Token{
    ID:      "04A2B3C4",
    Status:  token.StatusAccepted,
    GroupID: "",
    Account: token.Account{},
})

server := ocpp16.NewServer(decider.New(&tokens, new(boot.MemoryStore)), nil)

for _, idTag := range []string{"04a2b3c4", "FFFFFFFF"} {
    answer, err := server.Authorize(ctx, &apidecider.AuthorizeRequest{
        StationId: "CP001",
        IdTag:     idTag,
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    fmt.Println(idTag, answer.GetIdTagInfo().GetStatus())
}
```

Output:

```text
04a2b3c4 AUTHORIZATION_STATUS_ACCEPTED
FFFFFFFF AUTHORIZATION_STATUS_INVALID
```

## Reference

| Name | What it is |
| --- | --- |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp16#Server) | Server is the DeciderService of OCPP 1.6 on a decider.Decider. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp16#NewServer) | NewServer returns a Server that answers from dec, and gives the Certificate Signing Requests to signer. |
| [`Signer`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp16#Signer) | Signer gets the Certificate Signing Requests of the Charge Points signed. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp16).
This package is part of [`reference-csms`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Server]: https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp16#Server
[Signer]: https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp16#Signer
