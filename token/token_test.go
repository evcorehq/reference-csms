//go:build !functional && !integration

package token_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/reference-csms/token"
)

// tooLong is one character more than a token ID may have.
const tooLong = token.MaxIDLength + 1

func TestNewID(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"A",
		"04E91C2A8B6F80",
		strings.Repeat("a", token.MaxIDLength),
		" !~",
	} {
		got, err := token.NewID(text)
		if err != nil {
			t.Errorf("NewID(%.20q) error = %v", text, err)
		}

		if got.String() != text {
			t.Errorf("NewID(%.20q) = %.20q", text, got)
		}
	}
}

func TestNewIDErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text string
		want error
	}{
		{text: "", want: token.ErrEmptyID},
		{
			text: strings.Repeat("a", tooLong),
			want: token.ErrIDTooLong,
		},
		{text: "café", want: token.ErrIDNotPrintableASCII},
		{text: "tab\there", want: token.ErrIDNotPrintableASCII},
		{text: "del\x7f", want: token.ErrIDNotPrintableASCII},
	}

	for _, test := range tests {
		got, err := token.NewID(test.text)
		if !errors.Is(err, test.want) {
			t.Errorf(
				"NewID(%.20q) error = %v, want %v",
				test.text,
				err,
				test.want,
			)
		}

		if got != "" {
			t.Errorf(
				"NewID(%.20q) = %.20q on error, want empty",
				test.text,
				got,
			)
		}
	}
}

func TestIDEqual(t *testing.T) {
	t.Parallel()

	const card token.ID = "abc"

	tests := []struct {
		other token.ID
		want  bool
	}{
		{other: card, want: true},
		{other: "ABC", want: true},
		{other: "aBc", want: true},
		{other: "abd", want: false},
		{other: "abcd", want: false},
	}

	for _, test := range tests {
		got := card.Equal(test.other)
		if got != test.want {
			t.Errorf(
				"ID(%q).Equal(%q) = %v, want %v",
				card,
				test.other,
				got,
				test.want,
			)
		}
	}
}

func TestNewStatus(t *testing.T) {
	t.Parallel()

	for _, want := range []token.Status{
		token.StatusAccepted,
		token.StatusBlocked,
		token.StatusExpired,
		token.StatusInvalid,
	} {
		got, err := token.NewStatus(want.String())
		if err != nil || got != want {
			t.Errorf(
				"NewStatus(%q) = %q, %v; want %q, nil",
				want,
				got,
				err,
				want,
			)
		}
	}
}

func TestNewStatusErrors(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"",
		"accepted",
		"ConcurrentTx",
		"Unknown",
		"NoCredit",
	} {
		got, err := token.NewStatus(text)
		if !errors.Is(err, token.ErrInvalidStatus) || got != "" {
			t.Errorf(
				"NewStatus(%q) = %q, %v; want empty, %v",
				text, got, err, token.ErrInvalidStatus,
			)
		}
	}
}

func TestCheckBalance(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]error{
		"":                    nil,
		"0":                   nil,
		"-1.5":                nil,
		"123456789012.123456": nil,
		"1.1234567":           token.ErrInvalidBalance,
		"1234567890123":       token.ErrInvalidBalance,
		"1e3":                 token.ErrInvalidBalance,
		"ten":                 token.ErrInvalidBalance,
	} {
		err := token.CheckBalance(text)
		if !errors.Is(err, want) {
			t.Errorf("CheckBalance(%q) = %v; want %v", text, err, want)
		}
	}
}
