// Package token holds the token table of the reference CSMS.
//
// A driver presents an identifier at a Charging Station: an RFID card, a
// key fob, an app or a contract. OCPP 1.6 calls it idTag; OCPP 2.0.1 and
// 2.1 call it idToken. The station sends it to the CSMS in Authorize,
// StartTransaction or TransactionEvent, and the CSMS answers with an
// authorization status. The engine never stores these identifiers: deciding
// who may charge is a business answer, and business answers belong to the
// CSMS. This package is where the reference CSMS keeps them.
//
// A [Token] pairs an [ID] with the [Status] that the operator gives it. A
// [Store] keeps the tokens. [MemoryStore] is the in-memory Store for tests
// and small setups; the postgres package holds the PostgreSQL one.
//
// The package is version neutral. It stores only the statuses that every
// OCPP version defines with the same meaning, and it never builds an OCPP
// message: the Decider adapter of each version does that.
package token
