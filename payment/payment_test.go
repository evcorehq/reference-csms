//go:build !functional && !integration

package payment_test

import (
	"testing"
	"time"

	"github.com/evcorehq/reference-csms/payment"
)

const secret = "mysharedsecret"

// middle returns a time in the middle of an interval.
func middle() time.Time {
	return time.Unix(1_800_000_015, 0)
}

// A one-time password is valid in its own interval, and in the one before and
// after (C25, "Validation of TOTP").
func TestValidateTOTP(t *testing.T) {
	t.Parallel()

	moment := middle()

	password := payment.TOTP(secret, moment)
	if len(password) != payment.TOTPLength {
		t.Errorf("TOTP = %q; want %d characters", password, payment.TOTPLength)
	}

	for shift, want := range map[time.Duration]bool{
		0:                         true,
		-payment.TOTPValidity:     true,
		payment.TOTPValidity:      true,
		-2 * payment.TOTPValidity: false,
		2 * payment.TOTPValidity:  false,
	} {
		got := payment.ValidateTOTP(secret, password, moment.Add(shift))
		if got != want {
			t.Errorf("valid after %v = %v; want %v", shift, got, want)
		}
	}

	if payment.ValidateTOTP("another secret", password, moment) ||
		payment.ValidateTOTP(secret, "", moment) {
		t.Error("a wrong secret or password is valid")
	}
}

// The password follows the pseudocode of C25. The expected value was calculated
// with another program.
func TestTOTP_Vector(t *testing.T) {
	t.Parallel()

	const want = "TiaHBss8"

	if got := payment.TOTP(secret, middle()); got != want {
		t.Errorf("TOTP = %q; want %q", got, want)
	}
}

// C18.FR.09.
func TestIsVATNumber(t *testing.T) {
	t.Parallel()

	for number, want := range map[string]bool{
		"NL123456789B01":     true,
		"ESB12345678":        true,
		"DE123456789":        true,
		"":                   false,
		"NL":                 false,
		"NLABCDEF":           false,
		"US123456789":        false,
		"nl123456789b01":     false,
		"INVALID":            false,
		"NL1234567890123456": false,
	} {
		if got := payment.IsVATNumber(number); got != want {
			t.Errorf("IsVATNumber(%q) = %v; want %v", number, got, want)
		}
	}
}
