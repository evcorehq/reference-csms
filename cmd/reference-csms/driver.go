package main

// The reference CSMS reaches PostgreSQL through database/sql, with the pgx
// driver (plan "Technical stack"). This import registers it as "pgx".
import _ "github.com/jackc/pgx/v5/stdlib"
