//go:build !functional && !integration

package payment_test

import (
	"fmt"
	"time"

	"github.com/evcorehq/reference-csms/payment"
)

// The QR code of a station has a one-time password, which the CSMS checks (use
// case C25).
func ExampleValidateTOTP() {
	now := time.Now()
	password := payment.TOTP("shared secret", now)

	fmt.Println(payment.ValidateTOTP("shared secret", password, now))
	fmt.Println(payment.ValidateTOTP(
		"shared secret", password, now.Add(time.Hour),
	))
	// Output:
	// true
	// false
}

func ExampleIsVATNumber() {
	fmt.Println(payment.IsVATNumber("NL123456789B01"))
	fmt.Println(payment.IsVATNumber("123456789"))
	// Output:
	// true
	// false
}
