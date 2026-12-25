//go:build !unit && !functional

package postgres_test

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/reference-csms/internal/testutil/storetest"
	"github.com/evcorehq/reference-csms/postgres"
	"github.com/evcorehq/reference-csms/token"
	"github.com/evcorehq/testkit/testdb"
)

const (
	// cardID is a token ID for the tests.
	cardID token.ID = "a"
	// tooLong is one character more than a token ID may have.
	tooLong = token.MaxIDLength + 1
	// setupFailed reports a failed test setup.
	setupFailed = "setup: %v"
)

func newStore(t *testing.T) (*postgres.TokenStore, *sql.DB) {
	t.Helper()

	conn := testdb.Pool(t)

	return postgres.NewTokenStore(conn), conn
}

func TestTokenStore(t *testing.T) {
	t.Parallel()

	store, _ := newStore(t)
	storetest.Run(t, store)
}

func TestTokenStoreRejectsWhatTheTableForbids(t *testing.T) {
	t.Parallel()

	store, _ := newStore(t)

	for _, tok := range []token.Token{
		{ID: "", Status: token.StatusAccepted, GroupID: ""},
		{
			ID:      token.ID(strings.Repeat("a", tooLong)),
			Status:  token.StatusAccepted,
			GroupID: "",
		},
		{ID: cardID, Status: "ConcurrentTx", GroupID: ""},
		{ID: "caf\u00e9", Status: token.StatusAccepted, GroupID: ""},
	} {
		err := store.Put(t.Context(), tok)
		if err == nil {
			t.Errorf("Put(%.20v) error = nil, want a CHECK violation", tok)
		}
	}
}

// TestTokenStoreBadRows covers rows that break the token rules. The CHECK
// constraints forbid them, so the test drops the constraints first.
func TestTokenStoreBadRows(t *testing.T) {
	t.Parallel()

	for _, row := range []string{
		"INSERT INTO reference_csms.token (id, status) VALUES ('', 'Accepted')",
		"INSERT INTO reference_csms.token (id, status) VALUES ('a', 'Unknown')",
	} {
		store, conn := newStore(t)

		_, err := conn.ExecContext(t.Context(),
			"ALTER TABLE reference_csms.token DROP CONSTRAINT token_id_check, "+
				"DROP CONSTRAINT token_status_check; "+row,
		)
		if err != nil {
			t.Fatalf(setupFailed, err)
		}

		_, err = store.List(t.Context())
		if err == nil {
			t.Errorf("List after %q: error = nil", row)
		}
	}
}

func TestTokenStoreBadRowGet(t *testing.T) {
	t.Parallel()

	store, conn := newStore(t)

	_, err := conn.ExecContext(t.Context(),
		"ALTER TABLE reference_csms.token DROP CONSTRAINT token_status_check; "+
			"INSERT INTO reference_csms.token (id, status) "+
			"VALUES ('a', 'Unknown')",
	)
	if err != nil {
		t.Fatalf(setupFailed, err)
	}

	_, err = store.Get(t.Context(), cardID)
	if err == nil || errors.Is(err, token.ErrNotFound) {
		t.Errorf("Get error = %v, want a row error", err)
	}
}

func TestTokenStoreDatabaseErrors(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, conn := newStore(t)

	_, err := conn.ExecContext(ctx, "DROP TABLE reference_csms.token")
	if err != nil {
		t.Fatalf(setupFailed, err)
	}

	_, err = store.Get(ctx, cardID)
	if err == nil || errors.Is(err, token.ErrNotFound) {
		t.Errorf("Get error = %v, want a database error", err)
	}

	err = store.Put(ctx, token.Token{
		ID: cardID, Status: token.StatusAccepted, GroupID: "",
	})
	if err == nil {
		t.Error("Put error = nil, want a database error")
	}

	err = store.Delete(ctx, cardID)
	if err == nil || errors.Is(err, token.ErrNotFound) {
		t.Errorf("Delete error = %v, want a database error", err)
	}

	_, err = store.List(ctx)
	if err == nil {
		t.Error("List error = nil, want a database error")
	}
}
