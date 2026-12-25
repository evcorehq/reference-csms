package cost

import (
	"math/big"
)

// The units of an energy register. Wh is the default (UnitOfMeasureType).
const (
	unitWh  = "Wh"
	unitKWh = "kWh"
)

// maxMultiplier bounds the exponent of a unit, so that a station cannot ask for
// a number of any size.
const maxMultiplier = 12

// ten is the base of the exponent of a unit.
const ten = 10

// energyOf returns the energy of a value of the energy register, in Wh, or nil
// when it is no energy. An empty unit is the default.
func energyOf(value, unit string, multiplier int32) *big.Rat {
	energy, isNumber := new(big.Rat).SetString(value)

	factor := factorOf(unit, multiplier)
	if !isNumber || factor == nil {
		return nil
	}

	return energy.Mul(energy, factor)
}

// factorOf returns the number of Wh in one unit, or nil when unit is no unit of
// energy.
func factorOf(unit string, multiplier int32) *big.Rat {
	factor := big.NewRat(one, one)

	switch unit {
	case "", unitWh:
	case unitKWh:
		factor.SetInt64(wattHours)
	default:
		return nil
	}

	if multiplier > maxMultiplier || multiplier < -maxMultiplier {
		return nil
	}

	for range max(multiplier, -multiplier) {
		if multiplier > none {
			factor.Mul(factor, big.NewRat(ten, one))
		} else {
			factor.Mul(factor, big.NewRat(one, ten))
		}
	}

	return factor
}
