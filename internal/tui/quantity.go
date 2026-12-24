package tui

import (
	"math"
	"strings"

	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/fleet"
)

// anyQuantity is no quantity, so the Station screen picks one.
func anyQuantity() fleet.Quantity {
	return fleet.Quantity{
		Measurand: types.Measurand_MEASURAND_UNSPECIFIED,
		Phase:     types.Phase_PHASE_UNSPECIFIED,
		Location:  types.Location_LOCATION_UNSPECIFIED,
		Unit:      types.UnitOfMeasure_UNIT_OF_MEASURE_UNSPECIFIED,
	}
}

// quantityName returns the measurand with its phase and its location. It
// leaves out Outlet, the default of the spec (OCPP 1.6, section 7.43).
func quantityName(quantity fleet.Quantity) string {
	location := specName(quantity.Location)
	if quantity.Location == types.Location_LOCATION_OUTLET {
		location = ""
	}

	return strings.Join(present(
		specName(quantity.Measurand), specName(quantity.Phase), location,
	), " ")
}

// displayUnit returns the unit that the screen shows for a unit of the
// samples, and what a value is divided by to get there.
func displayUnit(unit types.UnitOfMeasure) (float64, string) {
	//nolint:exhaustive // the other units stay as they are
	switch unit {
	case types.UnitOfMeasure_UNIT_OF_MEASURE_W,
		types.UnitOfMeasure_UNIT_OF_MEASURE_WH,
		types.UnitOfMeasure_UNIT_OF_MEASURE_VA,
		types.UnitOfMeasure_UNIT_OF_MEASURE_VAR,
		types.UnitOfMeasure_UNIT_OF_MEASURE_VARH:
		return kilo, "k" + specName(unit)
	default:
		return 1, specName(unit)
	}
}

// isRegister tells that a measurand is a meter reading, which only grows.
func isRegister(measurand types.Measurand) bool {
	return strings.HasSuffix(specName(measurand), ".Register")
}

// lowest returns the lowest value, or 0 when there is none.
func lowest(values []float64) float64 {
	found := math.Inf(1)

	for _, value := range values {
		if value < found {
			found = value
		}
	}

	if math.IsInf(found, 1) {
		return 0
	}

	return found
}
