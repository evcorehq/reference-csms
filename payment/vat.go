package payment

import "regexp"

// vatForm is the form of a VAT number of the European Union: the country code
// and 2 to 12 letters or digits, of which at least one is a digit.
var vatForm = regexp.MustCompile(
	`^(AT|BE|BG|CY|CZ|DE|DK|EE|EL|ES|FI|FR|HR|HU|IE|IT|LT|LU|LV|MT|NL|PL|PT|` +
		`RO|SE|SI|SK|XI)[0-9A-Z]{0,11}[0-9][0-9A-Z]{0,11}$`,
)

// The lengths of a VAT number, with the country code.
const (
	minVATLength = 4
	maxVATLength = 14
)

// IsVATNumber reports whether number has the form of a VAT number of the
// European Union (C18.FR.09). It asks no register, so the number of no company
// passes too.
func IsVATNumber(number string) bool {
	return len(number) >= minVATLength && len(number) <= maxVATLength &&
		vatForm.MatchString(number)
}
