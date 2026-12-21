//go:build !unit && !functional

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/evcorehq/reference-csms/internal/testutil/pgtest"
	"github.com/evcorehq/testkit/testdb"
)

const (
	// runs is how often TestMigrate runs Migrate: the second run must find
	// every migration applied.
	runs = 2
	// okFile is a migration that works.
	okFile = "migrations/0001_ok.up.sql"
	// okScript creates one table.
	okScript = "CREATE TABLE reference_csms.ok (id int);"
	// setupFailed reports a failed test setup.
	setupFailed = "setup: %v"
)

// emptyDatabase returns a database of the test's own with nothing in it:
// the clone of the migrated template, less the schema of the program.
func emptyDatabase(t *testing.T) *sql.DB {
	t.Helper()

	conn := testdb.Pool(t)

	_, err := conn.ExecContext(
		t.Context(), "DROP SCHEMA reference_csms CASCADE",
	)
	if err != nil {
		t.Fatalf(setupFailed, err)
	}

	return conn
}

// Migrate builds an empty database, and a second run finds every migration
// applied.
func TestMigrate(t *testing.T) {
	t.Parallel()

	conn := emptyDatabase(t)

	for range runs {
		err := Migrate(t.Context(), conn)
		if err != nil {
			t.Fatalf("Migrate error = %v", err)
		}
	}

	var applied int

	err := conn.QueryRowContext(t.Context(),
		"SELECT count(*) FROM reference_csms.schema_migration",
	).Scan(&applied)
	if err != nil {
		t.Fatalf("count migrations: %v", err)
	}

	files, err := migrations.ReadDir(migrationsDir)
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}

	if applied != len(files) {
		t.Errorf("applied %d migrations, want %d", applied, len(files))
	}
}

func file(script string) *fstest.MapFile {
	return &fstest.MapFile{
		Data:    []byte(script),
		Mode:    fs.ModePerm,
		ModTime: time.Time{},
		Sys:     nil,
	}
}

// migrateCase is a migration run that must fail.
type migrateCase struct {
	name string
	// setup prepares the database before the run.
	setup string
	files fstest.MapFS
	// want is a part of the error text.
	want string
	// wantErr is the error the run must wrap, if any.
	wantErr error
}

// The start of a setup that makes the record table by hand.
const (
	record = "CREATE SCHEMA reference_csms; " +
		"CREATE TABLE reference_csms.schema_migration "
	plainRecord = record +
		"(version int, name text, applied_at timestamptz); " +
		"INSERT INTO reference_csms.schema_migration VALUES "
)

func TestMigrateErrors(t *testing.T) {
	t.Parallel()

	for _, test := range migrateErrorCases() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			checkMigrateFails(t, test)
		})
	}
}

func migrateErrorCases() []migrateCase {
	good := fstest.MapFS{okFile: file(okScript)}

	return []migrateCase{
		{
			name:    "bad SQL",
			setup:   "",
			files:   fstest.MapFS{okFile: file("CREATE TABLE (")},
			want:    "0001_ok: run",
			wantErr: nil,
		},
		{
			name:    "record table of another shape",
			setup:   record + "(version int, name int)",
			files:   good,
			want:    "0001_ok: read record",
			wantErr: nil,
		},
		{
			name: "record fails",
			setup: record + "(version int, name text, " +
				"applied_at timestamptz, must int NOT NULL)",
			files:   good,
			want:    "0001_ok: record",
			wantErr: nil,
		},
		{
			name: "commit fails",
			setup: "CREATE TABLE parent (id text PRIMARY KEY); " + record +
				"(version int, name text, " +
				"applied_at timestamptz DEFAULT now(), " +
				"parent text DEFAULT 'none' REFERENCES parent (id) " +
				"DEFERRABLE INITIALLY DEFERRED)",
			files:   good,
			want:    "0001_ok: commit",
			wantErr: nil,
		},
		{
			name:    "database newer than the program",
			setup:   plainRecord + "(1, 'ok', now()), (2, 'later', now())",
			files:   good,
			want:    "",
			wantErr: ErrUnknownVersion,
		},
		{
			name:    "released migration renamed",
			setup:   plainRecord + "(1, 'first', now())",
			files:   good,
			want:    "",
			wantErr: ErrChangedMigration,
		},
	}
}

func checkMigrateFails(t *testing.T, test migrateCase) {
	t.Helper()

	conn := emptyDatabase(t)

	if test.setup != "" {
		_, err := conn.ExecContext(t.Context(), test.setup)
		if err != nil {
			t.Fatalf(setupFailed, err)
		}
	}

	err := migrateFiles(t.Context(), conn, test.files)
	if err == nil ||
		!strings.Contains(err.Error(), test.want) ||
		test.wantErr != nil && !errors.Is(err, test.wantErr) {
		t.Fatalf(
			"migrate error = %v, want %q and %v", err, test.want, test.wantErr,
		)
	}
}

// TestMigrateNoRights runs the migrations as a role that may not create a
// schema, so the prelude fails.
func TestMigrateNoRights(t *testing.T) {
	t.Parallel()

	admin := emptyDatabase(t)
	dbURL := pgtest.URL(t, admin)
	role := "no_rights_" + strings.ToLower(time.Now().Format("150405999999999"))

	_, err := admin.ExecContext(t.Context(),
		"CREATE ROLE "+role+" LOGIN PASSWORD 'pw'; "+
			"REVOKE CREATE ON SCHEMA public FROM PUBLIC",
	)
	if err != nil {
		t.Fatalf(setupFailed, err)
	}

	t.Cleanup(func() {
		_, _ = admin.ExecContext(
			context.Background(), "DROP ROLE IF EXISTS "+role,
		)
	})

	parsed, err := url.Parse(dbURL)
	if err != nil {
		t.Fatalf(setupFailed, err)
	}

	parsed.User = url.UserPassword(role, "pw")
	limited := openURL(t, parsed.String())

	err = Migrate(t.Context(), limited)
	if err == nil || !strings.Contains(err.Error(), "prelude") {
		t.Fatalf("Migrate error = %v, want a prelude error", err)
	}

	_ = limited.Close()
}

func openURL(t *testing.T, dbURL string) *sql.DB {
	t.Helper()

	conn, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}
