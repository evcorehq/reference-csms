# reference-csms

```sh
go install github.com/evcorehq/reference-csms/cmd/reference-csms@latest
```

Command reference-csms runs the reference CSMS: a small CSMS on top of the
evcore OCPP engine.

It reads its settings from the environment, with the names of the engine's
settings table:

```text
OCPP_DATABASE_URL  Required. The PostgreSQL 19 database, as a URL:
                   postgres://user:password@host:5432/name. The
                   reference CSMS keeps its tables in the schema
                   reference_csms, so it can share a database with the
                   engine.
OCPP_OPERATOR_API_LISTEN_ADDRESS
                   Optional. Where the HTTP API listens, as host:port:
                   the token API, the boot answers and the operator
                   commands. The default is :8081.
OCPP_ENGINE_API_ADDRESS
                   Optional. The engine's API, as host:port, where the
                   operator commands go (gRPC). The default is
                   localhost:8080, the engine's own default.
OCPP_ENGINE_API_TOKEN
                   Required. The token of the engine's API: its
                   OCPP_API_TOKEN.
OCPP_ENGINE_API_CA_FILE
                   Optional. A PEM file with the CAs that signed the
                   certificate of the engine's API. It turns on TLS.
OCPP_DECIDER_LISTEN_ADDRESS
                   Optional. Where the Decider services listen, as
                   host:port. The default is :8082. Point the engine's
                   OCPP_DECIDER_ADDRESS at it.
OCPP_STATION_CA_CERT_FILE, OCPP_STATION_CA_KEY_FILE
                   Optional, both or neither. PEM files with the
                   certificate and the private key of a test Certificate
                   Authority, which signs the new certificates of the
                   Charge Points. Without them every
                   SignCertificate.req is Rejected.
OCPP_PRICE_PER_KWH Optional. The price of one kWh with taxes, such as
                   0.25, for the total cost in OCPP 2.0.1 and 2.1.
OCPP_V2G_CA_CERT_FILE, OCPP_V2G_CA_KEY_FILE
                   Optional, both or neither. PEM files with the
                   certificate and the private key of a test V2G root or
                   sub CA (ISO 15118). It signs the V2G certificates of
                   the stations of OCPP 2.0.1 and 2.1, and the contract
                   certificates of the EVs must be below it. Without them
                   each one of the two is refused.
OCPP_CONTRACT_PROVIDER_URL
                   Optional. The address of a contract certificate
                   provider with the HTTP API of the Hubject Plug&Charge
                   ecosystem. The requests of an EV for a contract
                   certificate go there (OCPP 2.0.1 and 2.1, M01 and M02).
                   Without it each one gets Failed.
OCPP_PUBLIC_URL    Optional. The address where a driver reaches the HTTP
                   API, such as https://csms.example.com. It starts the
                   address of a receipt in OCPP 2.1. Without it a
                   station gets no address.
OCPP_WEB_PAYMENT_SECRET
                   Optional. The shared secret of the QR codes of the
                   stations of OCPP 2.1 (WebPaymentsCtrlr.SharedSecret).
                   Without it no QR code is valid.
OCPP_LOG_LEVEL     Optional. debug, info (the default), warn or error.
```

At start it runs the migrations, opens its tables, and serves two things:

- An HTTP API with the token API of package
  github.com/evcorehq/reference-csms/tokenapi, the boot answers of package
  github.com/evcorehq/reference-csms/bootapi, the operator commands of package
  github.com/evcorehq/reference-csms/commandapi, the transaction limits of
  package github.com/evcorehq/reference-csms/chargingapi and the payments of
  package github.com/evcorehq/reference-csms/paymentapi.
- The Decider services of OCPP 1.6, 2.0.1 and 2.1, of the packages
  github.com/evcorehq/reference-csms/decider/ocpp16,
  github.com/evcorehq/reference-csms/decider/ocpp201 and
  github.com/evcorehq/reference-csms/decider/ocpp21, over gRPC, with no TLS.

It stops on SIGINT or SIGTERM: it stops taking requests and gives the ones in
progress up to 10 seconds to finish.

This package is part of [`reference-csms`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
