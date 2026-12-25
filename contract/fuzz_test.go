//go:build !functional && !integration

package contract_test

import (
	"errors"
	"testing"

	"github.com/evcorehq/reference-csms/contract"
)

// FuzzCheckChain checks the chain of an AuthorizeRequest, which comes from a
// station, on any text: without a root no chain is valid (C07.FR.17), and one
// that cannot be read is refused.
func FuzzCheckChain(f *testing.F) {
	f.Add("", "")
	f.Add("text", "NL-ABC-C00000001-X")
	f.Add("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n", "")

	f.Fuzz(func(t *testing.T, chain, emaid string) {
		err := contract.NewChecker(nil).
			CheckChain(t.Context(), chain, emaid)
		if !errors.Is(err, contract.ErrUnverified) &&
			!errors.Is(err, contract.ErrExpired) {
			t.Errorf("CheckChain(%q) = %v; want an error", chain, err)
		}
	})
}
