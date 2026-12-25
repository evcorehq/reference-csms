//go:build !functional && !integration

package token_test

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/evcorehq/reference-csms/internal/testutil/storetest"
	"github.com/evcorehq/reference-csms/token"
)

// workers is the number of goroutines of the concurrency test.
const workers = 8

func TestMemoryStore(t *testing.T) {
	t.Parallel()

	storetest.Run(t, new(token.MemoryStore))
}

func TestMemoryStoreConcurrent(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	var (
		store token.MemoryStore
		group sync.WaitGroup
	)

	for worker := range workers {
		group.Go(func() {
			tokenID := token.ID(fmt.Sprintf("id-%d", worker))
			_ = store.Put(
				ctx,
				token.Token{
					ID:      tokenID,
					Status:  token.StatusAccepted,
					GroupID: "",
					Account: token.Account{},
				},
			)
			_, _ = store.Get(ctx, tokenID)
			_, _ = store.List(ctx)
			_ = store.Delete(ctx, tokenID)
		})
	}

	group.Wait()

	list, err := store.List(ctx)
	if err != nil || !slices.Equal(list, []token.Token{}) {
		t.Errorf(
			"List after concurrent use = %v, %v; want empty, nil",
			list,
			err,
		)
	}
}
