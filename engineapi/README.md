# engineapi

```go
import "github.com/evcorehq/reference-csms/engineapi"
```

Package engineapi connects a program to the APIs of the evcore OCPP engine over
gRPC.

The engine asks for a token with each request (evcorehq/ocpp, ADR 0034). Its
APIs have TLS when the operator gives them a certificate.

## Example

A program usually passes os.Getenv. This example passes a fixed map.

```go
values := map[string]string{
    "OCPP_ENGINE_API_TOKEN": "0123456789abcdef0123456789abcdef",
}

conn, err := engineapi.Dial(engineapi.FromEnvironment(
    func(name string) string { return values[name] },
))
if err != nil {
    fmt.Println(err)

    return
}

// Send commands to the stations with this client.
_ = command.NewCommandServiceClient(conn)

fmt.Println(conn.Target())
fmt.Println(conn.Close())
```

Output:

```text
localhost:8080
<nil>
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `Address` | `string` | Address is the address of the APIs, as host:port. |
| `Token` | `string` | Token is the token of the APIs: the engine's OCPP_API_TOKEN. |
| `CAFile` | `string` | CAFile names a PEM file with the certificates of the CAs that signed the certificate of the engine. It turns on TLS. Empty: no TLS. |

## Reference

| Name | What it is |
| --- | --- |
| [`Dial`](https://pkg.go.dev/github.com/evcorehq/reference-csms/engineapi#Dial) | Dial returns a connection that sends the token with each call. |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/reference-csms/engineapi#Config) | Config says where the APIs of the engine are, and how to reach them. |
| [`FromEnvironment`](https://pkg.go.dev/github.com/evcorehq/reference-csms/engineapi#FromEnvironment) | FromEnvironment reads a Config through getenv, which is usually os.Getenv. |
| [`EnvAddress`](https://pkg.go.dev/github.com/evcorehq/reference-csms/engineapi#EnvAddress) | The environment variables that FromEnvironment reads. |
| [`EnvToken`](https://pkg.go.dev/github.com/evcorehq/reference-csms/engineapi#EnvToken) | The environment variables that FromEnvironment reads. |
| [`EnvCAFile`](https://pkg.go.dev/github.com/evcorehq/reference-csms/engineapi#EnvCAFile) | The environment variables that FromEnvironment reads. |
| [`DefaultAddress`](https://pkg.go.dev/github.com/evcorehq/reference-csms/engineapi#DefaultAddress) | DefaultAddress is the engine's own default port on this host. |
| [`ErrNoToken`](https://pkg.go.dev/github.com/evcorehq/reference-csms/engineapi#ErrNoToken) | ErrNoToken is returned by Dial when the token is empty. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/engineapi).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
