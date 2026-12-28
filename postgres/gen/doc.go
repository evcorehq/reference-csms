// Package gen holds the Go code that sqlc generates from the SQL of the
// reference CSMS: one method of [Queries] for each query in postgres/queries,
// with a struct for its arguments and one for its rows.
//
// Use package postgres and not this one. It implements the stores with these
// queries. The names and types here follow the tables and can change with every
// migration.
//
// Do not edit the other files of this package. Change the query, run sqlc, and
// commit the result.
package gen
