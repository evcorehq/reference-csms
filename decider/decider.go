package decider

import (
	"context"
	"errors"
	"fmt"

	"github.com/evcorehq/reference-csms/token"
)

// ErrUnknownToken is returned by [Decider.Authorize] when the token table
// has no token with the given ID.
//
// The Decider does not pick a status for an unknown identifier, because
// the versions differ: OCPP 2.0.1 and 2.1 have the status Unknown
// (AuthorizationStatusEnumType), OCPP 1.6 has not and answers Invalid
// (AuthorizationStatus, section 7.2). The adapter of each version maps
// this error to its own status.
var ErrUnknownToken = errors.New("decider: unknown token")

// Decider gives the business answers of the reference CSMS. Build it with
// [New]. It is safe for concurrent use when its [token.Store] is.
type Decider struct {
	tokens token.Store
}

// New returns a Decider that reads the token table from tokens.
func New(tokens token.Store) *Decider {
	return &Decider{tokens: tokens}
}

// Authorize returns the authorization status of the identifier tokenID, as
// the token table holds it. It returns [ErrUnknownToken] when the table has
// no such token, and the store's error, wrapped, when the store fails.
func (d *Decider) Authorize(
	ctx context.Context,
	tokenID token.ID,
) (token.Status, error) {
	found, err := d.tokens.Get(ctx, tokenID)
	if errors.Is(err, token.ErrNotFound) {
		return "", ErrUnknownToken
	}

	if err != nil {
		return "", fmt.Errorf("decider: authorize: %w", err)
	}

	return found.Status, nil
}
