package postgres

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
)

//go:embed migrations/*.up.sql
var migrations embed.FS

// migrationsDir is the directory of migrations in the embedded files.
const migrationsDir = "migrations"

// firstVersion is the version of the first migration.
const firstVersion = 1

// The groups of fileName: the version and the name.
const (
	versionGroup = 1
	nameGroup    = 2
)

// fileName is the form of a migration file name: NNNN_name.up.sql.
var fileName = regexp.MustCompile(`^(\d{4,})_([a-z0-9_]+)\.up\.sql$`)

// prelude starts the transaction of each migration. It takes an advisory
// lock until the transaction ends, so two programs that start at once do
// not run the same migration twice, and it creates the schema and the
// table that records the applied migrations. The lock key is fixed: the
// ASCII text "refcsms" read as an integer.
const prelude = `SELECT pg_advisory_xact_lock(32199637774593395);
CREATE SCHEMA IF NOT EXISTS reference_csms;
CREATE TABLE IF NOT EXISTS reference_csms.schema_migration (
	version integer PRIMARY KEY,
	name text NOT NULL,
	applied_at timestamptz NOT NULL DEFAULT now()
);`

// selectRecord reads the highest applied version and the name recorded
// for one version, empty when that version is not applied.
const selectRecord = `SELECT
	coalesce(max(version), 0),
	coalesce(max(name) FILTER (WHERE version = $1), '')
FROM reference_csms.schema_migration`

// insertRecord records an applied migration.
const insertRecord = `INSERT INTO reference_csms.schema_migration
	(version, name) VALUES ($1, $2)`

var (
	// ErrInvalidMigration reports a migration file whose name is not
	// NNNN_name.up.sql, or versions with a gap or a repeat.
	ErrInvalidMigration = errors.New("postgres: invalid migration")
	// ErrUnknownVersion reports that the database holds a migration that
	// the program does not have: the database is newer than the program.
	ErrUnknownVersion = errors.New(
		"postgres: database has an unknown migration",
	)
	// ErrChangedMigration reports that the database recorded a version
	// under another name: a released migration was renamed or replaced.
	ErrChangedMigration = errors.New(
		"postgres: migration changed after release",
	)
)

// migration is one migration file.
type migration struct {
	name    string
	script  string
	version int
}

// Migrate brings the schema reference_csms of db up to date.
//
// A migration is a file named NNNN_name.up.sql: a version of four or more
// digits, from 1 with no gap, and a short name. A released migration never
// changes; a change is a new migration. Migrate runs each migration not
// yet applied, in version order, in its own transaction, and records it in
// reference_csms.schema_migration. It is safe to call at every start and
// from several programs at once.
//
// This is the shape of the core's runner (evcorehq/ocpp, package
// migrate), for one schema. The reference CSMS keeps its own copy because
// it imports no engine package.
func Migrate(ctx context.Context, db *sql.DB) error {
	return migrateFiles(ctx, db, migrations)
}

// migrateFiles runs the migrations in the migrations directory of files.
func migrateFiles(ctx context.Context, conn *sql.DB, files fs.FS) error {
	list, err := readMigrations(files)
	if err != nil {
		return err
	}

	for _, next := range list {
		err = apply(ctx, conn, next, len(list))
		if err != nil {
			return fmt.Errorf(
				"postgres: migration %04d_%s: %w", next.version, next.name, err,
			)
		}
	}

	return nil
}

// readMigrations reads the migration files in version order.
func readMigrations(files fs.FS) ([]migration, error) {
	// The directory name is valid, so ReadDir lists it or finds it empty.
	entries, _ := fs.ReadDir(files, migrationsDir)

	list := make([]migration, len(entries))

	for index, entry := range entries {
		read, err := readMigration(files, entry.Name())
		if err != nil {
			return nil, err
		}

		// ReadDir sorts by name, and the version leads the name, so the
		// versions must count up from firstVersion.
		if read.version != index+firstVersion {
			return nil, fmt.Errorf(
				"%w: %s: version %d where %d was expected",
				ErrInvalidMigration, entry.Name(), read.version,
				index+firstVersion,
			)
		}

		list[index] = read
	}

	return list, nil
}

// readMigration reads the migration file name.
func readMigration(files fs.FS, name string) (migration, error) {
	parts := fileName.FindStringSubmatch(name)
	if parts == nil {
		return migration{}, fmt.Errorf(
			"%w: %q is not named NNNN_name.up.sql", ErrInvalidMigration, name,
		)
	}

	// The pattern allows digits only, so Atoi fails only on overflow.
	version, err := strconv.Atoi(parts[versionGroup])
	if err != nil {
		return migration{}, fmt.Errorf(
			"%w: %q: %w",
			ErrInvalidMigration,
			name,
			err,
		)
	}

	script, err := fs.ReadFile(files, migrationsDir+"/"+name)
	if err != nil {
		return migration{}, fmt.Errorf("read %s: %w", name, err)
	}

	return migration{
		name:    parts[nameGroup],
		script:  string(script),
		version: version,
	}, nil
}

// apply runs next in one transaction, unless it is applied already. last
// is the highest version the program has.
func apply(ctx context.Context, conn *sql.DB, next migration, last int) error {
	txn, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}

	// After a commit, Rollback does nothing.
	defer func() { _ = txn.Rollback() }()

	err = applyInTx(ctx, txn, next, last)
	if err != nil {
		return err
	}

	err = txn.Commit()
	if err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}

// applyInTx runs and records next in txn, unless it is recorded already.
func applyInTx(
	ctx context.Context,
	txn *sql.Tx,
	next migration,
	last int,
) error {
	_, err := txn.ExecContext(ctx, prelude)
	if err != nil {
		return fmt.Errorf("prelude: %w", err)
	}

	var (
		highest  int
		recorded string
	)

	err = txn.QueryRowContext(ctx, selectRecord, next.version).
		Scan(&highest, &recorded)
	if err != nil {
		return fmt.Errorf("read record: %w", err)
	}

	switch {
	case highest > last:
		return fmt.Errorf("%w: version %d", ErrUnknownVersion, highest)
	case recorded == next.name:
		return nil
	case recorded != "":
		return fmt.Errorf("%w: recorded as %q", ErrChangedMigration, recorded)
	}

	_, err = txn.ExecContext(ctx, next.script)
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}

	_, err = txn.ExecContext(ctx, insertRecord, next.version, next.name)
	if err != nil {
		return fmt.Errorf("record: %w", err)
	}

	return nil
}
