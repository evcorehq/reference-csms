// Package chargingapi is the HTTP API that the operator of the reference CSMS
// uses to steer the transactions of a Charging Station of OCPP 2.1.
//
//	PUT /stations/{id}/transaction-limit
//
// sets the limit of the transaction on the station (use case E16). The body is
// a TransactionLimitType as the spec writes it, with one or more of maxCost,
// maxEnergy (Wh), maxTime (s) and maxSoC (%). The station gets it once, in the
// response to its next TransactionEventRequest, so an operator can also set it
// before the transaction starts:
//
//	{"maxEnergy": 10000}
//
// It answers 409 when the station did not report the limit in the variable
// SupportedLimits of its TxCtrlr, because the CSMS must not send that limit
// (E16.FR.12). Read the variable with GetVariables first.
//
//	PUT /stations/{id}/charging-profiles
//
// turns the charging profiles for the charging needs of an EV off or on (use
// cases K15 to K20). They are on at the start:
//
//	{"provide": false}
//
// Both answer 204, 400 for an invalid body, 405 for another method and 413 for
// a body over 64 KiB. Errors have the body {"error": "..."}. The settings live
// in memory and are gone when the program stops.
//
// The API has no authentication of its own.
package chargingapi
