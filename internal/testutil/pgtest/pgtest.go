// Package pgtest helps the integration tests that need a database URL
// rather than a connection, such as the tests of the program, which reads
// its database from OCPP_DATABASE_URL.
//
// The tests get their database from testdb.Pool of
// github.com/evcorehq/testkit/testdb: a PostgreSQL 19 database of their
// own, in a container (docs/testing.md section 5).
package pgtest

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
)

// errNotPgx reports a database/sql connection that pgx does not hold.
var errNotPgx = errors.New("not a pgx connection")

// URL returns the URL of the database that db is connected to, with the
// user and password of the connection. db must use the pgx driver, as
// testdb.Pool does.
func URL(tb testing.TB, db *sql.DB) string {
	tb.Helper()

	conn, err := db.Conn(tb.Context())
	if err != nil {
		tb.Fatalf("pgtest: connect: %v", err)
	}

	defer func() { _ = conn.Close() }()

	var address string

	err = conn.Raw(func(driverConn any) error {
		pgxConn, ok := driverConn.(*stdlib.Conn)
		if !ok {
			return fmt.Errorf("%w: %T", errNotPgx, driverConn)
		}

		config := pgxConn.Conn().Config()
		address = (&url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(config.User, config.Password),
			Host: net.JoinHostPort(
				config.Host, strconv.Itoa(int(config.Port)),
			),
			Path:        "/" + config.Database,
			RawQuery:    "sslmode=disable",
			Opaque:      "",
			Fragment:    "",
			RawPath:     "",
			RawFragment: "",
			ForceQuery:  false,
			OmitHost:    false,
		}).String()

		return nil
	})
	if err != nil {
		tb.Fatalf("pgtest: read connection settings: %v", err)
	}

	return address
}
