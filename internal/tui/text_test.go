//go:build !functional && !integration

package tui

import (
	"strings"
	"testing"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
)

func TestClean(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"CARD-7":           "CARD-7",
		"Señal ▶":          "Señal ▶",
		"\x1b[2Jgone":      "\uFFFD[2Jgone",
		"a\nb\rc\x07":      "a\uFFFDb\uFFFDc\uFFFD",
		"\u202Ereversed":   "\uFFFDreversed",
		"\x1b]0;title\x07": "\uFFFD]0;title\uFFFD",
	}

	for text, want := range tests {
		if got := clean(text); got != want {
			t.Errorf("clean(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestFit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		line  string
		width int
		want  string
	}{
		{"abc", 5, "abc  "},
		{"abcdef", 3, "abc"},
		{"⚡⚡", 3, "⚡ "},
		{"any", 0, ""},
		{"any", -1, ""},
	}

	for _, test := range tests {
		if got := fit(test.line, test.width); got != test.want {
			t.Errorf(
				"fit(%q, %d) = %q, want %q",
				test.line, test.width, got, test.want,
			)
		}
	}
}

func TestSpread(t *testing.T) {
	t.Parallel()

	if got := spread("left", "right", 11); got != "left  right" {
		t.Errorf("spread = %q", got)
	}

	if got := spread("too long", "right", 8); got != "tooright" {
		t.Errorf("spread that cuts left = %q", got)
	}

	if got := spread("left", "right", 3); got != "rig" {
		t.Errorf("spread that cuts right = %q", got)
	}
}

func TestAgo(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 24, 22, 0, 0, 0, time.UTC)
	tests := map[time.Duration]string{
		-time.Second:     "0 s ago",
		59 * time.Second: "59 s ago",
		12 * time.Minute: "12 min ago",
		23 * time.Hour:   "23 h ago",
		50 * time.Hour:   "2 d ago",
	}

	for elapsed, want := range tests {
		if got := ago(now.Add(-elapsed), now); got != want {
			t.Errorf("ago(%v) = %q, want %q", elapsed, got, want)
		}
	}
}

// FuzzClean checks that no text can change the size of a line or bring an
// escape sequence to the terminal.
func FuzzClean(f *testing.F) {
	f.Add("CARD-7")
	f.Add("\x1b[31mred\n")
	f.Add("\u202Ereversed\xff")

	f.Fuzz(func(t *testing.T, text string) {
		line := fit(clean(text), 20)

		if width := lipgloss.Width(line); width != 20 {
			t.Errorf("fit(clean(%q)) is %d cells wide", text, width)
		}

		if strings.ContainsFunc(clean(text), unicode.IsControl) {
			t.Errorf("clean(%q) keeps a control character", text)
		}
	})
}
