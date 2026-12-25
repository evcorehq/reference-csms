package payment

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"time"
)

// The parameters of the one-time password. The station needs the same values in
// its component WebPaymentsCtrlr.
const (
	// TOTPValidity is how long a password is new: the Variable ValidityTime.
	TOTPValidity = 30 * time.Second
	// TOTPLength is the number of characters: the Variable Length.
	TOTPLength = 8
)

// base62 holds the characters of a one-time password.
const base62 = "0123456789abcdefghijklmnopqrstuvwxyz" +
	"ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// offsetMask takes the offset out of the last byte of the hash.
const offsetMask = 0x0F

// lastByte is the place of the last byte, from the end.
const lastByte = 1

// intervalBytes is the length of the time interval in the hash.
const intervalBytes = 8

// TOTP returns the one-time password for a shared secret at a moment: the "TOTP
// algorithm, version 1" of use case C25.
func TOTP(secret string, moment time.Time) string {
	interval := moment.Unix() / int64(TOTPValidity/time.Second)

	text := make([]byte, intervalBytes)
	//nolint:gosec // the time is after 1970
	binary.BigEndian.PutUint64(text, uint64(interval))

	hash := hmac.New(sha256.New, []byte(secret))
	_, _ = hash.Write(text)
	sum := hash.Sum(nil)

	offset := int(sum[len(sum)-lastByte] & offsetMask)
	password := make([]byte, TOTPLength)

	for index := range password {
		position := int(sum[(offset+index)%len(sum)]) % len(base62)
		password[index] = base62[position]
	}

	return string(password)
}

// ValidateTOTP reports whether password is the one of now, of the interval
// before or of the one after (C25, "Validation of TOTP").
func ValidateTOTP(secret, password string, now time.Time) bool {
	isValid := false

	for _, moment := range []time.Time{
		now.Add(-TOTPValidity), now, now.Add(TOTPValidity),
	} {
		if hmac.Equal([]byte(TOTP(secret, moment)), []byte(password)) {
			isValid = true
		}
	}

	return isValid
}
