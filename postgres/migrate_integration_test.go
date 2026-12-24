//go:build !unit && !functional

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/evcorehq/reference-csms/internal/testutil/pgtest"
	"github.com/evcorehq/testkit/testdb"
	"github.com/golang-migrate/migrate/v4"
)

const (
	// runs is how often TestMigrate runs Migrate: the second run must find
	// every migration applied.
	runs = 2
	// runners is how many programs start at once.
	runners = 8
	// okVersion is the version of okFile and of the first real migration.
	okVersion = 1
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

	if got := versionOf(t, conn); got != clean() {
		t.Errorf("version %+v, want %+v", got, clean())
	}
}

// version is a row of the version table.
type version struct {
	number int
	dirty  bool
}

// clean is the version once the first migration, the only one of these
// tests, is applied.
func clean() version {
	return version{number: okVersion, dirty: false}
}

func versionOf(t *testing.T, conn *sql.DB) version {
	t.Helper()

	var got version

	err := conn.QueryRowContext(t.Context(),
		"SELECT version, dirty FROM reference_csms.migration",
	).Scan(&got.number, &got.dirty)
	if err != nil {
		t.Fatalf("read version: %v", err)
	}

	return got
}

func file(script string) *fstest.MapFile {
	return &fstest.MapFile{
		Data:    []byte(script),
		Mode:    fs.ModePerm,
		ModTime: time.Time{},
		Sys:     nil,
	}
}

// PostgreSQL rolls back every statement of a failed file. The version
// stays dirty, and a corrected file is not tried without an operator.
func TestMigrateFailedMigration(t *testing.T) {
	t.Parallel()

	conn := emptyDatabase(t)

	err := migrateFiles(t.Context(), conn, fstest.MapFS{
		okFile: file(okScript + "CREATE TABLE ("),
	})
	if err == nil {
		t.Fatal("migrate: no error, want a syntax error")
	}

	failed := version{number: okVersion, dirty: true}
	if got := versionOf(t, conn); got != failed {
		t.Errorf("version %+v, want %+v", got, failed)
	}

	_, err = conn.ExecContext(t.Context(), okScript)
	if err != nil {
		t.Errorf("the failed migration left its table: %v", err)
	}

	err = migrateFiles(t.Context(), conn, fstest.MapFS{okFile: file(okScript)})

	_, isDirty := errors.AsType[migrate.ErrDirty](err)
	if !isDirty {
		t.Errorf("migrate again: error = %v, want ErrDirty", err)
	}
}

// A database that is newer than the program stops the start.
func TestMigrateUnknownVersion(t *testing.T) {
	t.Parallel()

	conn := testdb.Pool(t)

	_, err := conn.ExecContext(
		t.Context(), "UPDATE reference_csms.migration SET version = 999",
	)
	if err != nil {
		t.Fatalf(setupFailed, err)
	}

	err = Migrate(t.Context(), conn)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Migrate error = %v, want fs.ErrNotExist", err)
	}
}

// Programs that start at once on an empty database all succeed: the
// migration runs once.
func TestMigrateConcurrent(t *testing.T) {
	t.Parallel()

	conn := emptyDatabase(t)

	var (
		group sync.WaitGroup
		start = make(chan struct{})
		errs  = make(chan error, runners)
	)

	for range runners {
		group.Go(func() {
			<-start

			errs <- Migrate(t.Context(), conn)
		})
	}

	close(start)
	group.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf("Migrate error = %v", err)
		}
	}
}

// TestMigrateNoRights runs the migrations as a role that may not create a
// schema, so Migrate cannot start.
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
	if err == nil || !strings.Contains(err.Error(), "create schema") {
		t.Fatalf("Migrate error = %v, want a create schema error", err)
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
