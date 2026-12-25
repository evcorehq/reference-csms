//go:build !unit && !functional

package postgres_test

import (
	"testing"

	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/internal/testutil/storetest"
	"github.com/evcorehq/reference-csms/postgres"
	"github.com/evcorehq/testkit/testdb"
)

func TestBootStore(t *testing.T) {
	t.Parallel()

	storetest.RunBoot(t, postgres.NewBootStore(testdb.Pool(t)))
}

// The CHECK constraints refuse what the package boot refuses. A row that
// breaks the rules all the same is an error, and so is a missing table.
func TestBootStoreErrors(t *testing.T) {
	t.Parallel()

	const station, interval = "CS-1", 5

	ctx := t.Context()
	conn := testdb.Pool(t)
	store := postgres.NewBootStore(conn)
	bad := boot.Answer{Status: "Unknown", Interval: interval}

	if store.Put(ctx, station, bad) == nil {
		t.Error("Put of an unknown status: error = nil")
	}

	_, err := conn.ExecContext(ctx,
		"ALTER TABLE reference_csms.boot_answer "+
			"DROP CONSTRAINT boot_answer_status_check",
	)
	if err != nil {
		t.Fatalf(setupFailed, err)
	}

	err = store.Put(ctx, station, bad)
	if err != nil {
		t.Fatalf(setupFailed, err)
	}

	_, err = store.Get(ctx, station)
	if err == nil {
		t.Error("Get of a bad row: error = nil")
	}

	_, err = conn.ExecContext(ctx, "DROP TABLE reference_csms.boot_answer")
	if err != nil {
		t.Fatalf(setupFailed, err)
	}

	_, err = store.Get(ctx, station)
	if err == nil {
		t.Error("Get without the table: error = nil")
	}
}
