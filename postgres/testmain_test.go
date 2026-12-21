package postgres

import (
	"os"
	"testing"

	"github.com/evcorehq/testkit/testdb"
)

// TestMain starts PostgreSQL 19 for the integration tests and migrates
// their template database with Migrate, as the program does on start.
func TestMain(m *testing.M) { os.Exit(testdb.Run(m, Migrate)) }
