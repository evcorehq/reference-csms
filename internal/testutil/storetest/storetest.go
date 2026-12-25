// Package storetest checks that a token.Store keeps the rules of the
// token.Store interface. Each Store implementation runs [Run] in its tests.
package storetest

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/evcorehq/reference-csms/token"
)

// The tokens of the test. The IDs differ in case from the ones the test
// looks up, because a Store ignores case.
const (
	idA token.ID = "A"
	idB token.ID = "b"
	idC token.ID = "c"
)

// Run checks store, which must be empty.
func Run(t *testing.T, store token.Store) {
	t.Helper()

	ctx := t.Context()

	checkEmpty(ctx, t, store)
	put(
		ctx,
		t,
		store,
		token.Token{
			ID:      idB,
			Status:  token.StatusBlocked,
			GroupID: "",
			Account: token.Account{},
		},
		token.Token{
			ID:      idA,
			Status:  token.StatusAccepted,
			GroupID: "",
			Account: token.Account{},
		},
		full(token.StatusExpired),
	)
	checkGetIgnoresCase(ctx, t, store)

	// Put with the same ID in another case replaces the token and keeps the
	// new case.
	put(ctx, t, store, token.Token{
		ID:      "B",
		Status:  token.StatusInvalid,
		GroupID: idC,
		Account: token.Account{},
	})
	checkList(ctx, t, store, []token.Token{
		{
			ID:      idA,
			Status:  token.StatusAccepted,
			GroupID: "",
			Account: token.Account{},
		},
		{
			ID:      "B",
			Status:  token.StatusInvalid,
			GroupID: idC,
			Account: token.Account{},
		},
		full(token.StatusExpired),
	})
	checkDelete(ctx, t, store)
}

// full returns a token of a driver with every part of an account.
func full(status token.Status) token.Token {
	return token.Token{
		ID: idC, Status: status, GroupID: idA,
		Account: token.Account{
			Balance:        "-12.50",
			Tariff:         `{"currency":"EUR", "tariffId":"T1"}`,
			EnergyTransfer: "AC_BPT,DC",
		},
	}
}

func checkEmpty(ctx context.Context, t *testing.T, store token.Store) {
	t.Helper()

	_, err := store.Get(ctx, idA)
	if !errors.Is(err, token.ErrNotFound) {
		t.Fatalf(
			"Get on an empty store: error = %v, want %v",
			err,
			token.ErrNotFound,
		)
	}

	err = store.Delete(ctx, idA)
	if !errors.Is(err, token.ErrNotFound) {
		t.Fatalf(
			"Delete on an empty store: error = %v, want %v",
			err,
			token.ErrNotFound,
		)
	}

	checkList(ctx, t, store, []token.Token{})
}

func put(
	ctx context.Context,
	t *testing.T,
	store token.Store,
	tokens ...token.Token,
) {
	t.Helper()

	for _, tok := range tokens {
		err := store.Put(ctx, tok)
		if err != nil {
			t.Fatalf("Put(%v) error = %v", tok, err)
		}
	}
}

func checkGetIgnoresCase(ctx context.Context, t *testing.T, store token.Store) {
	t.Helper()

	got, err := store.Get(ctx, "a")
	if err != nil {
		t.Fatalf("Get(a) error = %v", err)
	}

	want := token.Token{
		ID:      idA,
		Status:  token.StatusAccepted,
		GroupID: "",
		Account: token.Account{},
	}
	if got != want {
		t.Errorf("Get(a) = %v, want %v", got, want)
	}
}

func checkList(
	ctx context.Context,
	t *testing.T,
	store token.Store,
	want []token.Token,
) {
	t.Helper()

	got, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List error = %v", err)
	}

	if !slices.Equal(got, want) {
		t.Errorf("List = %v, want %v", got, want)
	}
}

func checkDelete(ctx context.Context, t *testing.T, store token.Store) {
	t.Helper()

	err := store.Delete(ctx, "C")
	if err != nil {
		t.Fatalf("Delete(C) error = %v", err)
	}

	_, err = store.Get(ctx, idC)
	if !errors.Is(err, token.ErrNotFound) {
		t.Errorf(
			"Get(c) after Delete: error = %v, want %v",
			err,
			token.ErrNotFound,
		)
	}
}
