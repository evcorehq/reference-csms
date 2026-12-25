package decider

import (
	"context"
	"errors"
	"fmt"

	"github.com/evcorehq/reference-csms/boot"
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
// [New]. It is safe for concurrent use when its stores are.
type Decider struct {
	tokens token.Store
	boots  boot.Store
}

// New returns a Decider that reads the token table from tokens and the boot
// answers from boots.
func New(tokens token.Store, boots boot.Store) *Decider {
	return &Decider{tokens: tokens, boots: boots}
}

// Boot returns the answer that the station gets when it boots, or the error of
// the store, wrapped.
func (d *Decider) Boot(
	ctx context.Context,
	stationID string,
) (boot.Answer, error) {
	answer, err := d.boots.Get(ctx, stationID)
	if err != nil {
		return boot.Answer{}, fmt.Errorf("decider: boot: %w", err)
	}

	return answer, nil
}

// Authorize returns the token with the identifier tokenID, as the token table
// holds it: its authorization status and its group. It returns
// [ErrUnknownToken] when the table has no such token, and the store's error,
// wrapped, when the store fails.
func (d *Decider) Authorize(
	ctx context.Context,
	tokenID token.ID,
) (token.Token, error) {
	found, err := d.tokens.Get(ctx, tokenID)
	if errors.Is(err, token.ErrNotFound) {
		return token.Token{}, ErrUnknownToken
	}

	if err != nil {
		return token.Token{}, fmt.Errorf("decider: authorize: %w", err)
	}

	return found, nil
}
