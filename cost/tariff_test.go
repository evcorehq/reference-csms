//go:build !functional && !integration

package cost_test

import (
	"errors"
	"testing"

	"github.com/evcorehq/reference-csms/cost"
)

func TestNewTariff_refuses(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"", "cheap", "-1", "1/3", "1e9", "0x1", ".5", "1.", " 1",
	} {
		_, err := cost.NewTariff(text)
		if !errors.Is(err, cost.ErrInvalidPrice) {
			t.Errorf("NewTariff(%q) error = %v, want %v",
				text, err, cost.ErrInvalidPrice)
		}
	}
}
