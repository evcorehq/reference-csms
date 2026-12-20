package token

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Store keeps the token table.
//
// A Store matches IDs without regard to case (see [ID]). Get returns
// [ErrNotFound] when no token has the ID. Put adds the token, or replaces
// the token with the same ID, and keeps the case of the new ID. Delete
// returns [ErrNotFound] when no token has the ID. List returns every
// token, ordered by the ID in lower case.
type Store interface {
	Get(ctx context.Context, tokenID ID) (Token, error)
	Put(ctx context.Context, tok Token) error
	Delete(ctx context.Context, tokenID ID) error
	List(ctx context.Context) ([]Token, error)
}

// MemoryStore is a [Store] that keeps the tokens in memory. It is safe for
// concurrent use. Its zero value is an empty store, ready to use.
type MemoryStore struct {
	mu     sync.RWMutex
	tokens map[string]Token
}

var _ Store = (*MemoryStore)(nil)

// Get returns the token with the given ID, or [ErrNotFound].
func (m *MemoryStore) Get(_ context.Context, tokenID ID) (Token, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	found, ok := m.tokens[tokenID.key()]
	if !ok {
		return Token{}, ErrNotFound
	}

	return found, nil
}

// Put adds tok, or replaces the token with the same ID.
func (m *MemoryStore) Put(_ context.Context, tok Token) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.tokens == nil {
		m.tokens = make(map[string]Token)
	}

	m.tokens[tok.ID.key()] = tok

	return nil
}

// Delete removes the token with the given ID, or returns [ErrNotFound].
func (m *MemoryStore) Delete(_ context.Context, tokenID ID) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := tokenID.key()

	_, ok := m.tokens[key]
	if !ok {
		return ErrNotFound
	}

	delete(m.tokens, key)

	return nil
}

// List returns every token, ordered by the ID in lower case.
func (m *MemoryStore) List(_ context.Context) ([]Token, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tokens := slices.Collect(maps.Values(m.tokens))
	if tokens == nil {
		tokens = []Token{}
	}

	slices.SortFunc(tokens, func(a, b Token) int {
		return strings.Compare(a.ID.key(), b.ID.key())
	})

	return tokens, nil
}
