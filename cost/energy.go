package cost

import (
	"math/big"

	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"github.com/evcorehq/ocppapi/ocpp201/types"
)

// register is the measurand of the energy that a vehicle took. A sampled value
// without a measurand has this one (SampledValueType, field measurand).
const register = types.
	MeasurandEnumType_MEASURAND_ENUM_TYPE_ENERGY_ACTIVE_IMPORT_REGISTER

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

// readings returns the values of the energy register in the events, in Wh and
// in the order of the events.
func readings(events ...*messages.TransactionEventRequest) []*big.Rat {
	found := []*big.Rat{}

	for _, event := range events {
		for _, meterValue := range event.GetMeterValue() {
			found = append(found, energies(meterValue)...)
		}
	}

	return found
}

// energies returns the values of the energy register in meterValue, in Wh.
func energies(meterValue *types.MeterValueType) []*big.Rat {
	found := []*big.Rat{}

	for _, sample := range meterValue.GetSampledValue() {
		if value := energyOf(sample); value != nil {
			found = append(found, value)
		}
	}

	return found
}

// energyOf returns the energy of a sampled value, in Wh, or nil when it is no
// value of the energy register of all phases.
func energyOf(sample *types.SampledValueType) *big.Rat {
	isRegister := sample.GetMeasurand() == register ||
		sample.GetMeasurand() ==
			types.MeasurandEnumType_MEASURAND_ENUM_TYPE_UNSPECIFIED

	if !isRegister || sample.GetPhase() !=
		types.PhaseEnumType_PHASE_ENUM_TYPE_UNSPECIFIED {
		return nil
	}

	value, isNumber := new(big.Rat).SetString(sample.GetValue())
	factor := factorOf(sample.GetUnitOfMeasure())

	if !isNumber || factor == nil {
		return nil
	}

	return value.Mul(value, factor)
}

// factorOf returns the number of Wh in one unit, or nil when unit is no unit of
// energy.
func factorOf(unit *types.UnitOfMeasureType) *big.Rat {
	factor := big.NewRat(one, one)

	switch {
	case unit == nil || unit.Unit == nil || unit.GetUnit() == unitWh:
	case unit.GetUnit() == unitKWh:
		factor.SetInt64(wattHours)
	default:
		return nil
	}

	multiplier := unit.GetMultiplier()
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
