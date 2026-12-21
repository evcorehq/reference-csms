//go:build !functional && !integration

package token_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/reference-csms/token"
)

// FuzzNewID checks token.NewID on any text, as the token API passes it the
// id of a request path. OCPP 1.6 section 7.15: a CiString holds printable
// ASCII only.
func FuzzNewID(f *testing.F) {
	longest := strings.Repeat("x", token.MaxIDLength)
	seeds := []string{
		"CARD-1", "a/b c", " ", "~", "", "café", "\x00", "\x7f",
		longest, longest + "y",
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(checkNewID)
}

// checkNewID checks one input of FuzzNewID: a rejection has a token error
// and the zero ID; an accepted ID keeps text and round-trips.
func checkNewID(t *testing.T, text string) {
	t.Helper()

	got, err := token.NewID(text)
	if err != nil {
		if !isIDError(err) || got != "" {
			t.Fatalf("NewID(%q) = %q, %v; want a token error and \"\"",
				text, got, err)
		}

		return
	}

	again, err := token.NewID(got.String())
	if err != nil || again != got || got.String() != text {
		t.Fatalf("NewID(%q) does not round-trip: %q, then %q, %v",
			text, got, again, err)
	}
}

// isIDError reports whether err is one of the errors of token.NewID.
func isIDError(err error) bool {
	return errors.Is(err, token.ErrEmptyID) ||
		errors.Is(err, token.ErrIDTooLong) ||
		errors.Is(err, token.ErrIDNotPrintableASCII)
}
