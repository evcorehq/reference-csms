//go:build !unit && !integration

package postgres

import (
	"database/sql"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// createOK is a migration script that works.
const createOK = "CREATE TABLE reference_csms.ok (id int);"

func plainFile(script string) *fstest.MapFile {
	return &fstest.MapFile{
		Data:    []byte(script),
		Mode:    fs.ModePerm,
		ModTime: time.Time{},
		Sys:     nil,
	}
}

// TestMigrateInvalidFiles needs no database: Migrate reads every file
// before it connects.
func TestMigrateInvalidFiles(t *testing.T) {
	t.Parallel()

	for _, files := range []fstest.MapFS{
		{"migrations/0001_ok.sql": plainFile(createOK)},
		{"migrations/1_ok.up.sql": plainFile(createOK)},
		{"migrations/0002_ok.up.sql": plainFile(createOK)},
		{"migrations/99999999999999999999_ok.up.sql": plainFile(createOK)},
	} {
		err := migrateFiles(t.Context(), nil, files)
		if !errors.Is(err, ErrInvalidMigration) {
			t.Errorf(
				"migrate %v: error = %v, want %v",
				files,
				err,
				ErrInvalidMigration,
			)
		}
	}

	err := migrateFiles(t.Context(), nil, fstest.MapFS{
		"migrations/0001_dir.up.sql/x": plainFile(""),
	})
	if err == nil || !strings.Contains(err.Error(), "read 0001_dir.up.sql") {
		t.Errorf("migrate a directory: error = %v, want a read error", err)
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
	if err == nil || !strings.Contains(err.Error(), "begin") {
		t.Fatalf("Migrate on a closed database: error = %v, want begin", err)
	}
}
