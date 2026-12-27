// Package charging keeps what the reference CSMS must know about the running
// transactions of OCPP 2.0.1 and 2.1, and gives the answers that depend on it:
//
//   - The limit of a transaction in cost, energy, time or state of charge (use
//     case E16), from the operator, a prepaid card (C17) or a payment (C24 and
//     C25). The station gets only the limits that it reported in
//     TxCtrlr.SupportedLimits (E16.FR.12), so read that variable with
//     GetVariables first.
//   - A charging profile for the charging needs of an EV (K15 to K20, Q01 and
//     Q02), and whether the schedule of the EV stays within it.
//   - The values of a dynamic charging profile (K28).
//   - The charging profile of a transaction again, when the station resumes the
//     transaction (B13.FR.31 and E17.FR.15).
//
// A station of OCPP 2.0.1 has only the charging profile for the needs of an EV
// and its schedule (K15 to K17). The rest is new in OCPP 2.1.
//
// [Sessions] is all of it. It is also the connection to the engine that the
// other parts of the CSMS use, so it sees each charging profile that a station
// accepts.
//
// The state lives in memory and is gone when the program stops. A real CSMS
// keeps it in its database. The charging profiles are simple too: one period
// with the largest power that the EV asks for.
package charging
