# cost

```go
import "github.com/evcorehq/reference-csms/cost"
```

Package cost gives the running and the final cost of a transaction of OCPP 2.0.1
and 2.1 (use cases I02 and I03, Show EV Driver Running Total Cost During
Charging and Final Total Cost After Charging).

The CSMS returns the running cost in the field totalCost of the answer to a
TransactionEventRequest with eventType Updated (I02.FR.01). "When Total Cost is
known to the CSMS", the CSMS sends it in the field totalCost of the answer to
the TransactionEventRequest that ends the transaction (I03.FR.02).
[Calculator201.TotalCost] and [Calculator21.TotalCost] give both: the energy of
the transaction so far, times one price per kWh. The field includes taxes, so
the price must include them too.

The energy is the difference between the first and the last value of the
measurand Energy.Active.Import.Register. The last one must be in the event that
the CSMS answers, because the cost is the one at that moment. The first one can
be in an earlier event, which the Calculator reads from the engine, with its
Data API.

The package reference also explains:

- [When the cost is not known](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#hdr-When_the_cost_is_not_known)
- [A tariff for tests](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#hdr-A_tariff_for_tests)

## Example

A transaction took 5 kWh. The engine has its first event, with the meter value
at the start.

```go
tariff, err := cost.NewTariff("0.25")
if err != nil {
    fmt.Println(err)

    return
}

engine := having(metered(energy("1000")))
ended := metered(energy("6000"))

total, isKnown := cost.NewCalculator201(tariff, engine).
    TotalCost(context.Background(), stationID, ended)
fmt.Println(total, isKnown)
```

Output:

```text
1.25 true
```

## Reference

| Name | What it is |
| --- | --- |
| [`Calculator201`](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#Calculator201) | Calculator201 gives the running and the final cost of transactions of OCPP 2.0.1. |
| [`NewCalculator201`](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#NewCalculator201) | NewCalculator201 returns a Calculator201 that uses tariff. |
| [`Calculator21`](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#Calculator21) | Calculator21 gives the running and the final cost of transactions of OCPP 2.1. |
| [`NewCalculator21`](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#NewCalculator21) | NewCalculator21 returns a Calculator21 that uses tariff. |
| [`Tariff`](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#Tariff) | Tariff is a price for each kWh. |
| [`NewTariff`](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#NewTariff) | NewTariff returns the Tariff with the given price for each kWh: a decimal such as "0.25", with taxes, in the currency of the station, and "0" for free. |
| [`Transactions201`](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#Transactions201) | Transactions201 gives the events of a transaction of OCPP 2.0.1 that the engine has. |
| [`Transactions21`](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#Transactions21) | Transactions21 gives the events of a transaction of OCPP 2.1 that the engine has. |
| [`ErrInvalidPrice`](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#ErrInvalidPrice) | ErrInvalidPrice is returned by NewTariff for a text that is no price. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/reference-csms/cost).
This package is part of [`reference-csms`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `pkgreadme`._

[Calculator201.TotalCost]: https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#Calculator201.TotalCost
[Calculator21.TotalCost]: https://pkg.go.dev/github.com/evcorehq/reference-csms/cost#Calculator21.TotalCost
