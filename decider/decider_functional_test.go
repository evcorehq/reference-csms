//go:build !unit && !integration

package decider_test

import (
	"context"
	"errors"
	"testing"

	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/token"
)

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
		token.Token{ID: "ACCEPTED", Status: token.StatusAccepted},
	)
	_ = tokens.Put(ctx, token.Token{ID: "BLOCKED", Status: token.StatusBlocked})

	dec := decider.New(&tokens)

	tests := map[token.ID]token.Status{
		"ACCEPTED": token.StatusAccepted,
		"accepted": token.StatusAccepted,
		"BLOCKED":  token.StatusBlocked,
	}

	for tokenID, want := range tests {
		got, err := dec.Authorize(ctx, tokenID)
		if err != nil || got != want {
			t.Errorf(
				"Authorize(%q) = %q, %v; want %q, nil",
				tokenID,
				got,
				err,
				want,
			)
		}
	}
}

func TestAuthorizeUnknownToken(t *testing.T) {
	t.Parallel()

	got, err := decider.New(new(token.MemoryStore)).Authorize(t.Context(), "X")
	if !errors.Is(err, decider.ErrUnknownToken) || got != "" {
		t.Errorf(
			"Authorize = %q, %v; want empty, %v",
			got,
			err,
			decider.ErrUnknownToken,
		)
	}
}

func TestAuthorizeStoreError(t *testing.T) {
	t.Parallel()

	got, err := decider.New(new(failingStore)).Authorize(t.Context(), "X")
	if !errors.Is(err, errStore) || errors.Is(err, decider.ErrUnknownToken) {
		t.Errorf("Authorize error = %v, want it to wrap only %v", err, errStore)
	}

	if got != "" {
		t.Errorf("Authorize = %q on error, want empty", got)
	}
}
