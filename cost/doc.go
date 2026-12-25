// Package cost gives the total cost of a transaction of OCPP 2.0.1 (use case
// I03, Show EV Driver Final Total Cost After Charging).
//
// "When Total Cost is known to the CSMS", the CSMS sends it in the field
// totalCost of the answer to the TransactionEventRequest that ends the
// transaction (I03.FR.02). [Calculator.TotalCost] gives it: the energy of the
// transaction times one price per kWh.
//
// The energy is the difference between the first and the last value of the
// measurand Energy.Active.Import.Register. The last one must be in the event
// that ends the transaction. The first one can be in an earlier event, which
// the Calculator reads from the engine, with its Data API.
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
// OCPP 2.0.1 does not say how a CSMS makes its prices.
package cost
