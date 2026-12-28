# ocpp21

```go
import "github.com/evcorehq/reference-csms/decider/ocpp21"
```

Package ocpp21 serves the Decider of the reference CSMS to the engine, on the
OCPP 2.1 Decider API of github.com/evcorehq/ocppapi.

[Server] implements the DeciderService. The engine calls it for the business
answers of the CSMS, and the Server gives them:

- BootNotification: the answer that the operator set for the station, or
  Accepted (use cases B01 to B03).
- Authorize and TransactionEvent: idTokenInfo with the status and the group of
  the idToken in the token table. An idToken the table does not hold is Unknown.
  An idToken of type NoAuthorization (C02.FR.02) or DirectPayment (C18.FR.05) is
  Accepted. A prepaid card without money is NoCredit (C17.FR.02). A
  TransactionEvent without an idToken gets no idTokenInfo.
- Authorize: the certificateStatus of a contract certificate (C07), and the
  tariff (I08.FR.01) and the energy transfers (Q01.FR.01) of the driver.
- TransactionEvent: the transactionLimit when the CSMS sets one (E16.FR.02), and
  the running or the final cost in totalCost, when it is known (I02.FR.01 and
  I03.FR.02).
- NotifyEVChargingNeeds, NotifyEVChargingSchedule and PullDynamicScheduleUpdate:
  from the charging profiles of the running transactions (K15 to K20 and K28).
- OpenPeriodicEventStream: Accepted (N11.FR.03).
- VatNumberValidation: Accepted for a VAT number of the European Union
  (C18.FR.09).
- NotifySettlement: the address of the receipt, when the CSMS gives it
  (C21.FR.03).
- SignCertificate: Accepted when package renewal accepts the request
  (A02.FR.11). Without a Certificate Authority for the certificateType, Rejected
  (A02.FR.12).
- GetCertificateStatus: the OCSP response (M06.FR.03).
- Get15118EVCertificate: a contract for the EV (M01 and M02).
- DataTransfer: UnknownVendorId, because the reference CSMS implements no vendor
  extension (P02.FR.06).

Each answer needs its own part of [Services]. Without that part the Server gives
the answer that promises nothing: Rejected, Failed or no value.

When a store fails, the Server answers the call with the gRPC code Unavailable
and never guesses a status. The engine then sends the fallback of ADR 0017.

## Example

The engine asks the reference CSMS whether an idToken may charge. A program
registers the Server on a grpc.Server with
apidecider.RegisterDeciderServiceServer; here it is called directly.

```go
ctx := context.Background()

var tokens token.MemoryStore

_ = tokens.Put(ctx, token.Token{
    ID:      "04A2B3C4",
    Status:  token.StatusAccepted,
    GroupID: "FLEET",
    Account: token.Account{},
})

server := ocpp21.NewServer(
    decider.New(&tokens, new(boot.MemoryStore)), ocpp21.Services{},
)

for _, idToken := range []string{"04a2b3c4", "FFFFFFFF"} {
    request := new(messages.AuthorizeRequest)
    request.IdToken = new(types.IdTokenType)
    request.IdToken.IdToken = idToken
    request.IdToken.Type = "ISO14443"

    answer, err := server.Authorize(ctx, &apidecider.AuthorizeRequest{
        StationId: "CS001",
        Request:   request,
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    info := answer.GetResponse().GetIdTokenInfo()
    fmt.Println(
        idToken, info.GetStatus(), info.GetGroupIdToken().GetIdToken(),
    )
}
```

Output:

```text
04a2b3c4 AUTHORIZATION_STATUS_ENUM_TYPE_ACCEPTED FLEET
FFFFFFFF AUTHORIZATION_STATUS_ENUM_TYPE_UNKNOWN
```

## Reference

| Name | What it is |
| --- | --- |
| [`Certificates`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#Certificates) | Certificates checks contract certificates. |
| [`Contracts`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#Contracts) | Contracts gives the contract certificates for an EV. |
| [`Costs`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#Costs) | Costs gives the cost of a transaction. |
| [`Payments`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#Payments) | Payments holds the ad hoc payments. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#Server) | Server is the DeciderService of OCPP 2.1 on a decider.Decider. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#NewServer) | NewServer returns a Server that answers from dec and services. |
| [`Services`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#Services) | Services holds what the Server needs next to the Decider. |
| [`Sessions`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#Sessions) | Sessions holds the running transactions. |
| [`Signer`](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#Signer) | Signer gets the Certificate Signing Requests of the Charging Stations signed. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21).
This package is part of [`reference-csms`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Server]: https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#Server
[Services]: https://pkg.go.dev/github.com/evcorehq/reference-csms/decider/ocpp21#Services
