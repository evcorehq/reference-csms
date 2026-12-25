//go:build !unit && !integration

package decider_test

import (
	"context"
	"errors"
	"testing"

	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/token"
)

// stationID is the station of the tests.
const stationID = "CP001"

var errStore = errors.New("store down")

// failingStore is a token.Store whose Get fails.
type failingStore struct {
	token.MemoryStore
}

func (*failingStore) Get(context.Context, token.ID) (token.Token, error) {
	return token.Token{}, errStore
}

func TestAuthorize(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	var tokens token.MemoryStore

	_ = tokens.Put(
		ctx,
		token.Token{
			ID:      "ACCEPTED",
			Status:  token.StatusAccepted,
			GroupID: "",
			Account: token.Account{},
		},
	)
	_ = tokens.Put(ctx, token.Token{
		ID:      "BLOCKED",
		Status:  token.StatusBlocked,
		GroupID: "",
		Account: token.Account{},
	})

	dec := decider.New(&tokens, new(boot.MemoryStore))

	tests := map[token.ID]token.Status{
		"ACCEPTED": token.StatusAccepted,
		"accepted": token.StatusAccepted,
		"BLOCKED":  token.StatusBlocked,
	}

	for tokenID, want := range tests {
		got, err := dec.Authorize(ctx, tokenID)
		if err != nil || got.Status != want {
			t.Errorf(
				"Authorize(%q) = %q, %v; want %q, nil",
				tokenID,
				got.Status,
				err,
				want,
			)
		}
	}
}

func TestAuthorizeUnknownToken(t *testing.T) {
	t.Parallel()

	got, err := decider.New(new(token.MemoryStore), new(boot.MemoryStore)).
		Authorize(t.Context(), "X")
	if !errors.Is(err, decider.ErrUnknownToken) || got.ID != "" {
		t.Errorf(
			"Authorize = %v, %v; want empty, %v",
			got,
			err,
			decider.ErrUnknownToken,
		)
	}
}

func TestAuthorizeStoreError(t *testing.T) {
	t.Parallel()

	got, err := decider.New(new(failingStore), new(boot.MemoryStore)).
		Authorize(t.Context(), "X")
	if !errors.Is(err, errStore) || errors.Is(err, decider.ErrUnknownToken) {
		t.Errorf("Authorize error = %v, want it to wrap only %v", err, errStore)
	}

	if got.ID != "" {
		t.Errorf("Authorize = %v on error, want empty", got)
	}
}

// failingBoots is a boot.Store whose Get fails.
type failingBoots struct {
	boot.MemoryStore
}

func (*failingBoots) Get(context.Context, string) (boot.Answer, error) {
	return boot.Answer{}, errStore
}

func TestBoot(t *testing.T) {
	t.Parallel()

	const interval = 5

	want := boot.Answer{Status: boot.StatusPending, Interval: interval}
	boots := new(boot.MemoryStore)
	_ = boots.Put(t.Context(), stationID, want)

	got, err := decider.New(new(token.MemoryStore), boots).
		Boot(t.Context(), stationID)
	if err != nil || got != want {
		t.Errorf("Boot = %v, %v; want %v", got, err, want)
	}

	_, err = decider.New(new(token.MemoryStore), new(failingBoots)).
		Boot(t.Context(), stationID)
	if !errors.Is(err, errStore) {
		t.Errorf("Boot error = %v, want it to wrap %v", err, errStore)
	}
}
