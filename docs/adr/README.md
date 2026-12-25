# Architecture decision records

Each file records one decision: its context, the decision and its
consequences. Copy [0000-template.md](0000-template.md) to the next free
number, with a short name in lower case and hyphens, for example
`0001-store-port.md`.

A decision is never edited away. To change one, write a new record that
supersedes it, and set the old record's status to "Superseded by NNNN".

| ADR | Title | Status |
| --- | --- | --- |
| [0001](0001-testcontainers-for-integration-tests.md) | testcontainers-go for integration tests | Accepted |
| [0002](0002-home-of-the-migration-runner.md) | Home of the migration runner | Superseded by 0004 |
| [0003](0003-terminal-ui-with-charm.md) | A terminal UI with the Charm libraries | Accepted |
| [0004](0004-golang-migrate.md) | golang-migrate runs the migrations | Accepted |
| [0005](0005-test-certificate-authority.md) | A test Certificate Authority for certificate renewal | Accepted |
| [0006](0006-ocsp-for-contract-certificates.md) | golang.org/x/crypto/ocsp checks contract certificates | Accepted |
| [0007](0007-transactions-in-memory.md) | Running transactions of OCPP 2.1 stay in memory | Accepted |
