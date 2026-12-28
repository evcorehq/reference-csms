# contract

```go
import "github.com/evcorehq/reference-csms/contract"
```

Package contract serves the contracts of EV drivers for ISO 15118 (Plug &
Charge) in the reference CSMS.

[Checker] checks the contract certificate of an AuthorizeRequest (use case C07),
and gets the status of a certificate for a station (M06). It asks the OCSP
responder that the certificate, or the station, names.

[Provider] passes the requests of an EV for a contract certificate (M01 and M02)
to a contract certificate provider, and gives the EV its answers.

## Example

An EV with two contracts asks for them one after the other (use case M01).

```go
const answer = `{"access_token": "token", "CCPResponse": {"emaidContent": [
    {"messageDef": {"certificateInstallationRes": "gAE="}},
    {"messageDef": {"certificateInstallationRes": "gAI="}}]}}`

server := httptest.NewServer(http.HandlerFunc(
    func(writer http.ResponseWriter, _ *http.Request) {
        _, _ = fmt.Fprint(writer, answer)
    },
))
defer server.Close()

chains := int32(10)
request := new(messages.Get15118EVCertificateRequest)
request.MaximumContractCertificateChains = &chains

provider := contract.NewProvider(server.URL)

for range 2 {
    exi, remaining, err := provider.Next(
        context.Background(), "CS001", request,
    )
    if err != nil {
        fmt.Println(err)

        return
    }

    fmt.Println(exi, *remaining)
}
```

Output:

```text
gAE= 1
gAI= 0
```

## Reference

| Name | What it is |
| --- | --- |
| [`Checker`](https://pkg.go.dev/github.com/evcorehq/reference-csms/contract#Checker) | Checker checks certificates. |
| [`NewChecker`](https://pkg.go.dev/github.com/evcorehq/reference-csms/contract#NewChecker) | NewChecker returns a Checker that trusts the chains below roots: the V2G and MO root certificates. |
| [`Provider`](https://pkg.go.dev/github.com/evcorehq/reference-csms/contract#Provider) | Provider gets contract certificates from a contract certificate provider with the HTTP API of the Hubject Plug&Charge ecosystem. |
| [`NewProvider`](https://pkg.go.dev/github.com/evcorehq/reference-csms/contract#NewProvider) | NewProvider returns a Provider. |
| [`ErrExpired`](https://pkg.go.dev/github.com/evcorehq/reference-csms/contract#ErrExpired) | ErrExpired: a certificate of the chain has expired (C07.FR.15). |
| [`ErrRevoked`](https://pkg.go.dev/github.com/evcorehq/reference-csms/contract#ErrRevoked) | ErrRevoked: a certificate of the chain is revoked (C07.FR.16). |
| [`ErrUnverified`](https://pkg.go.dev/github.com/evcorehq/reference-csms/contract#ErrUnverified) | ErrUnverified: the chain is not valid, or nobody can say whether it is (C07.FR.17). |
| [`ErrProvider`](https://pkg.go.dev/github.com/evcorehq/reference-csms/contract#ErrProvider) | ErrProvider means that the contract certificate provider gave no contract. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/contract).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Checker]: https://pkg.go.dev/github.com/evcorehq/reference-csms/contract#Checker
[Provider]: https://pkg.go.dev/github.com/evcorehq/reference-csms/contract#Provider
