package cost

import (
	"math/big"
)

// The numbers of readings that matter: with none, or with one only, there is no
// difference.
const (
	none = 0
	one  = 1
	two  = 2
)

// total returns the cost of a transaction, as a decimal such as "1.25". last
// holds the readings of its last event, and earlier returns those of the
// events before it. It returns false when the cost is not known.
func (t Tariff) total(
	last []*big.Rat,
	earlier func() []*big.Rat,
) (string, bool) {
	if t.isFree() {
		return t.of(new(big.Rat)), true
	}

	if len(last) == none {
		return "", false
	}

	all := append(earlier(), last...)
	if len(all) < two {
		return "", false
	}

	energy := new(big.Rat).Sub(all[len(all)-one], all[none])
	if energy.Sign() < none {
		return "", false
	}

	return t.of(energy), true
}
