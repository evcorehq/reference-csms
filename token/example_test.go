//go:build !functional && !integration

package token_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/reference-csms/token"
)

// The operator adds a card to the token table. The station later presents
// the same card in lower case: idTag and idToken are case insensitive, so
// the store finds it.
func ExampleMemoryStore() {
	ctx := context.Background()

	cardID, err := token.NewID("04E91C2A8B6F80")
	if err != nil {
		fmt.Println(err)

		return
	}

	var tokens token.MemoryStore

	_ = tokens.Put(ctx, token.Token{
		ID:      cardID,
		Status:  token.StatusAccepted,
		GroupID: "",
		Account: token.Account{},
	})

	got, err := tokens.Get(ctx, "04e91c2a8b6f80")
	fmt.Println(got.ID, got.Status, err)
	// Output: 04E91C2A8B6F80 Accepted <nil>
}

func ExampleNewStatus() {
	_, err := token.NewStatus("ConcurrentTx")
	fmt.Println(err)
	// Output: token: invalid status: "ConcurrentTx"
}
