// Package cost gives the running and the final cost of a transaction of OCPP
// 2.0.1 and 2.1 (use cases I02 and I03, Show EV Driver Running Total Cost
// During Charging and Final Total Cost After Charging).
//
// The CSMS returns the running cost in the field totalCost of the answer to a
// TransactionEventRequest with eventType Updated (I02.FR.01).
// "When Total Cost is known to the CSMS", the CSMS sends it in the field
// totalCost of the answer to the TransactionEventRequest that ends the
// transaction (I03.FR.02). [Calculator201.TotalCost] and
// [Calculator21.TotalCost] give both: the energy of the transaction so far,
// times one price per kWh. The field includes taxes, so the price must include
// them too.
//
// The energy is the difference between the first and the last value of the
// measurand Energy.Active.Import.Register. The last one must be in the event
// that the CSMS answers, because the cost is the one at that moment. The first
// one can be in an earlier event, which the Calculator reads from the engine,
// with its Data API.
//
// # When the cost is not known
//
// "To indicate a free transaction, the CSMS SHALL set totalCost to 0.00. Thus
// omitting totalCost does not imply that the transaction was free"
// (I03.FR.04). So the Calculator says that it does not know the cost, and
// never gives zero, when the station sent no meter values or the engine
// cannot be reached. With the price 0 every transaction is free, whatever its
// meter values are.
//
// # A tariff for tests
//
// One price for all stations and all drivers is enough for tests and demos.
// The spec does not say how a CSMS makes its prices.
package cost
