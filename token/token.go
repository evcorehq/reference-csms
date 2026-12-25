package token

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// MaxIDLength is the longest [ID] the token table accepts, in characters.
//
// It is the longest identifier of the three versions: idToken in OCPP 2.1
// is identifierString[0..255] (OCPP 2.1 Part 2, IdTokenType). OCPP 1.6
// idTag is an IdToken, a CiString20Type (sections 7.28 and 7.15), and
// OCPP 2.0.1 idToken is identifierString[0..36] (OCPP 2.0.1 Part 2,
// IdTokenType). The engine of each version enforces its own limit and
// character set on the wire.
const MaxIDLength = 255

// The printable ASCII characters, the only ones an [ID] may hold.
const (
	firstPrintable = ' '
	lastPrintable  = '~'
)

var (
	// ErrEmptyID is returned for an empty [ID].
	ErrEmptyID = errors.New("token: empty id")
	// ErrIDTooLong is returned for an [ID] longer than [MaxIDLength].
	ErrIDTooLong = errors.New("token: id too long")
	// ErrIDNotPrintableASCII is returned for an [ID] with a character
	// outside printable ASCII.
	ErrIDNotPrintableASCII = errors.New("token: id is not printable ASCII")
	// ErrInvalidStatus is returned for a [Status] the token table does not
	// store.
	ErrInvalidStatus = errors.New("token: invalid status")
	// ErrInvalidBalance is returned for a balance that is no decimal.
	ErrInvalidBalance = errors.New("token: invalid balance")
	// ErrNotFound is returned by a [Store] when no token has the given [ID].
	ErrNotFound = errors.New("token: not found")
)

// ID is the identifier a driver presents: idTag in OCPP 1.6, idToken in
// OCPP 2.0.1 and 2.1.
//
// IDs are case insensitive. OCPP 1.6 says of IdToken: "It is a case
// insensitive string" (section 7.28), and OCPP 2.0.1 and 2.1 say "IdToken
// is case insensitive" (IdTokenType). Compare two IDs with [ID.Equal], not
// with ==. A [Store] keeps one token per ID, whatever its case.
//
// IDs hold printable ASCII only. Every version allows no more: a 1.6
// CiString is "Only printable ASCII allowed", and the 2.x
// identifierString is a fixed set of ASCII characters. ASCII also makes
// the case rule the same in Go and in PostgreSQL.
type ID string

// NewID returns text as an ID. It returns [ErrEmptyID] for an empty
// string, [ErrIDTooLong] for a string longer than [MaxIDLength] and
// [ErrIDNotPrintableASCII] for a string with any other character than
// printable ASCII (from space to tilde).
func NewID(text string) (ID, error) {
	if text == "" {
		return "", ErrEmptyID
	}

	if len(text) > MaxIDLength {
		return "", fmt.Errorf(
			"%w: %d characters, at most %d",
			ErrIDTooLong, len(text), MaxIDLength,
		)
	}

	for index := range len(text) {
		char := text[index]
		if char < firstPrintable || char > lastPrintable {
			return "", fmt.Errorf(
				"%w: byte %#x at %d", ErrIDNotPrintableASCII, char, index,
			)
		}
	}

	return ID(text), nil
}

// String returns the identifier as text, in the case it was given.
func (id ID) String() string {
	return string(id)
}

// Equal reports whether id and other are the same identifier, ignoring
// case.
func (id ID) Equal(other ID) bool {
	return strings.EqualFold(string(id), string(other))
}

// key is the form of id that a Store uses to find it: id in lower case.
func (id ID) key() string {
	return strings.ToLower(string(id))
}

// Status is the authorization status the operator gives a token.
//
// The token table stores only the four statuses that OCPP 1.6
// (AuthorizationStatus, section 7.2) and OCPP 2.0.1 and 2.1
// (AuthorizationStatusEnumType) define with the same meaning. ConcurrentTx
// is not stored: it follows from the transactions of the moment.
type Status string

// The statuses of the token table.
const (
	// StatusAccepted: the identifier is allowed for charging.
	StatusAccepted Status = "Accepted"
	// StatusBlocked: the identifier has been blocked.
	StatusBlocked Status = "Blocked"
	// StatusExpired: the identifier has expired.
	StatusExpired Status = "Expired"
	// StatusInvalid: the identifier is unknown or not valid.
	StatusInvalid Status = "Invalid"
)

// NewStatus returns text as a Status. It returns [ErrInvalidStatus] for any
// text other than Accepted, Blocked, Expired or Invalid. The match is case
// sensitive, as the enumerations of the spec are.
func NewStatus(text string) (Status, error) {
	switch status := Status(text); status {
	case StatusAccepted, StatusBlocked, StatusExpired, StatusInvalid:
		return status, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, text)
	}
}

// String returns the status as text.
func (s Status) String() string {
	return string(s)
}

// balanceForm is the form of a balance: a decimal, or nothing.
var balanceForm = regexp.MustCompile(`^(-?\d{1,12}(\.\d{1,6})?)?$`)

// CheckBalance returns [ErrInvalidBalance] when text is neither empty nor a
// decimal with at most 12 digits before the point and 6 after it.
func CheckBalance(text string) error {
	if !balanceForm.MatchString(text) {
		return fmt.Errorf("%w: %q", ErrInvalidBalance, text)
	}

	return nil
}

// Token is one row of the token table.
type Token struct {
	// ID is the identifier the driver presents.
	ID ID
	// Status is the authorization status the CSMS answers for ID.
	Status Status
	// GroupID is the group of the token: parentIdTag in OCPP 1.6,
	// groupIdToken in OCPP 2.0.1 and 2.1. Tokens of one group can stop each
	// other's transactions. Empty means no group.
	GroupID ID
	// Account is what the CSMS knows about the driver. Only OCPP 2.1 uses it.
	Account Account
}

// Account is what the CSMS knows about the driver of a token. The zero value is
// a driver without a prepaid card, a tariff or a list of energy transfers.
type Account struct {
	// Balance is the money on a prepaid card, as a decimal, or empty when the
	// token is no prepaid card (OCPP 2.1 use case C17).
	Balance string
	// Tariff is the TariffType of the driver in the JSON of the spec, or empty
	// (use case I08).
	Tariff string
	// EnergyTransfer holds the energy transfers that the driver may use
	// (EnergyTransferModeEnumType), separated by commas, or empty when the CSMS
	// has no list (use case Q01).
	EnergyTransfer string
}
