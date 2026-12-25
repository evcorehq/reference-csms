package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/evcorehq/reference-csms/postgres/gen"
	"github.com/evcorehq/reference-csms/token"
)

// TokenStore is the [token.Store] on the token table. Build it with
// [NewTokenStore]. It is safe for concurrent use.
type TokenStore struct {
	queries *gen.Queries
}

var _ token.Store = (*TokenStore)(nil)

// noRows is the count of rows a statement changed when it found none.
const noRows = 0

// NewTokenStore returns a TokenStore on conn. Run [Migrate] on the database
// first.
func NewTokenStore(conn *sql.DB) *TokenStore {
	return &TokenStore{queries: gen.New(conn)}
}

// Get returns the token with the given ID, ignoring case, or
// [token.ErrNotFound].
func (s *TokenStore) Get(
	ctx context.Context,
	tokenID token.ID,
) (token.Token, error) {
	row, err := s.queries.GetToken(ctx, tokenID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return token.Token{}, token.ErrNotFound
	}

	if err != nil {
		return token.Token{}, fmt.Errorf("postgres: get token: %w", err)
	}

	return fromRow(gen.ListTokensRow(row))
}

// Put adds tok, or replaces the token with the same ID, ignoring case.
func (s *TokenStore) Put(ctx context.Context, tok token.Token) error {
	err := s.queries.PutToken(ctx, gen.PutTokenParams{
		ID:      tok.ID.String(),
		Status:  tok.Status.String(),
		GroupID: tok.GroupID.String(),

		Balance:        tok.Account.Balance,
		Tariff:         tok.Account.Tariff,
		EnergyTransfer: tok.Account.EnergyTransfer,
	})
	if err != nil {
		return fmt.Errorf("postgres: put token: %w", err)
	}

	return nil
}

// Delete removes the token with the given ID, ignoring case, or returns
// [token.ErrNotFound].
func (s *TokenStore) Delete(ctx context.Context, tokenID token.ID) error {
	deleted, err := s.queries.DeleteToken(ctx, tokenID.String())
	if err != nil {
		return fmt.Errorf("postgres: delete token: %w", err)
	}

	if deleted == noRows {
		return token.ErrNotFound
	}

	return nil
}

// List returns every token, ordered by the ID in lower case.
func (s *TokenStore) List(ctx context.Context) ([]token.Token, error) {
	rows, err := s.queries.ListTokens(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: list tokens: %w", err)
	}

	tokens := make([]token.Token, len(rows))
	for index, row := range rows {
		tokens[index], err = fromRow(row)
		if err != nil {
			return nil, err
		}
	}

	return tokens, nil
}

// fromRow builds a token from a row. The table's CHECK constraints keep
// rows valid, so an error here means the data was changed outside this
// package.
func fromRow(row gen.ListTokensRow) (token.Token, error) {
	tokenID, err := token.NewID(row.ID)
	if err != nil {
		return token.Token{}, fmt.Errorf("postgres: token row: %w", err)
	}

	tokenStatus, err := token.NewStatus(row.Status)
	if err != nil {
		return token.Token{}, fmt.Errorf("postgres: token row: %w", err)
	}

	// The CHECK of group_id is the rule of token.NewID.
	return token.Token{
		ID: tokenID, Status: tokenStatus, GroupID: token.ID(row.GroupID),
		Account: token.Account{
			Balance:        row.Balance,
			Tariff:         row.Tariff,
			EnergyTransfer: row.EnergyTransfer,
		},
	}, nil
}
