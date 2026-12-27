# 0007. Running transactions stay in memory

- Status: Accepted
- Date: 2026-12-25

## Context

Some answers of the CSMS depend on the running transaction. In OCPP 2.0.1 it is
only the second one of this list:

- The limit of a transaction goes out once, and only when the station does not
  report a lower one (E16.FR.02 and E16.FR.08).
- An EV gets a charging profile for its needs, and its schedule must stay within
  it (K15.FR.07 and K15.FR.12).
- The station gets the profile again when it resumes the transaction
  (E17.FR.15), and can pull the values of a dynamic one (K28.FR.07).

The engine has the transactions in its Data API. It does not keep charging
profiles, because a CSMS owns them.

## Decision

The package `charging` keeps this state in memory. It is also the connection to
the engine for the other parts of the CSMS, so it sees each charging profile
that a station accepts, whoever sent it.

The stations of OCPP 2.0.1 and 2.1 share this state. The package works on the
messages of OCPP 2.1, because they have every field of the ones of OCPP 2.0.1.
Code for each version would have the same rules twice.

## Consequences

- There are no new tables, and no reads from the database for each event.
- The state is gone when the program stops: a transaction that is running then
  gets no charging profile again after a power loss. That is enough for tests
  and demos. A real CSMS keeps the state in its database.
- The limits that a station supports (`TxCtrlr.SupportedLimits`) are gone too.
  The CSMS sends no limit until an operator reads that variable again.
- Only one instance of the reference CSMS can run.
