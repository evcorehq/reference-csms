//go:build !functional && !integration

package decider_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/token"
)

func ExampleDecider_Authorize() {
	ctx := context.Background()

	var tokens token.MemoryStore

	_ = tokens.Put(ctx, token.Token{
		ID:      "CARD-1",
		Status:  token.StatusBlocked,
		GroupID: "",
		Account: token.Account{},
	})

	d := decider.New(&tokens, new(boot.MemoryStore))

	found, err := d.Authorize(ctx, "CARD-1")
	fmt.Println(found.Status, err)

	_, err = d.Authorize(ctx, "CARD-2")
	fmt.Println(errors.Is(err, decider.ErrUnknownToken))
	// Output:
	// Blocked <nil>
	// true
}
