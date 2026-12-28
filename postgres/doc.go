// Package postgres keeps the data of the reference CSMS in PostgreSQL 19 or
// later.
//
// Every table lives in the PostgreSQL schema reference_csms, so the
// reference CSMS can share a database with the engine, whose pieces keep
// their own schemas.
//
// [Migrate] creates and updates the tables. It runs the embedded
// migrations (files NNNN_name.up.sql) in version order, each once, with
// golang-migrate, and keeps the version in reference_csms.migration.
// [TokenStore] is the [token.Store] on the table reference_csms.token, and
// [BootStore] is the [boot.Store] on the table reference_csms.boot_answer.
//
// # Getting started
//
// Open the database with the pgx driver, run the migrations, and give the
// stores to the packages that need them:
//
//	database, err := sql.Open("pgx", os.Getenv("OCPP_DATABASE_URL"))
//	// ...
//	err = postgres.Migrate(ctx, database)
//	// ...
//	tokens := postgres.NewTokenStore(database)
//	answers := postgres.NewBootStore(database)
//
// # The SQL
//
// All SQL is written by hand: the queries in the queries directory, the
// schema in the migrations directory. sqlc generates the Go code of package
// github.com/evcorehq/reference-csms/postgres/gen from them.
//
// The package works on a database/sql handle. [Migrate] needs one of the
// pgx driver (github.com/jackc/pgx/v5/stdlib).
package postgres
