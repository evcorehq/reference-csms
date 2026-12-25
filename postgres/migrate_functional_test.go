//go:build !unit && !integration

package postgres

import (
	"database/sql"
	"io/fs"
	"slices"
	"strings"
	"testing"
)

// golang-migrate skips a file with a wrong name and accepts a gap or a
// renamed file, so this list is the check. Add each new migration at the
// end, and never change a released line.
func TestMigrationsAreTheReleasedOnes(t *testing.T) {
	t.Parallel()

	want := []string{
		"migrations/0001_token.up.sql",
		"migrations/0002_group_and_boot.up.sql",
		"migrations/0003_driver_account.up.sql",
	}

	got, err := fs.Glob(migrations, migrationsDir+"/*")
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("files = %v (%v), want %v", got, err, want)
	}
}

func TestMigrateClosedDatabase(t *testing.T) {
	t.Parallel()

	conn, err := sql.Open("pgx", "postgres://localhost/none")
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	_ = conn.Close()

	err = Migrate(t.Context(), conn)
	if err == nil || !strings.Contains(err.Error(), "connect") {
		t.Fatalf("Migrate on a closed database: error = %v, want connect", err)
	}
}
