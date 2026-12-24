package fleet

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/evcorehq/ocppapi/ocpp16/types"
)

const (
	// maxSamples is the number of samples a connector keeps of a quantity.
	maxSamples = 1440
	// kilo is the factor of the units kW, kWh, kVA, kvar and kvarh.
	kilo = 1000
	// noFactor is the factor of a unit without a prefix.
	noFactor = 1
	// floatBits is the size of the numbers that samples hold.
	floatBits = 64
	// noValue stands beside false, for a value that is not there.
	noValue = 0
	// anySign asks math.IsInf for both infinities.
	anySign = 0
)

// Quantity is what a series of samples measures. Its fields are never
// UNSPECIFIED where the spec has a default (OCPP 1.6, section 7.43); a
// value for all phases together has the phase UNSPECIFIED.
type Quantity struct {
	Measurand types.Measurand
	Phase     types.Phase
	Location  types.Location
	Unit      types.UnitOfMeasure
}

// Sample is a measured value. It is a float64, good enough to show and not
// to bill: the events hold the exact text.
type Sample struct {
	At    time.Time
	Value float64
}

// Quantities returns what the connector has samples of, ordered by
// measurand, phase, location and unit.
func (c *Connector) Quantities() []Quantity {
	return slices.SortedFunc(maps.Keys(c.series), compareQuantities)
}

// Samples returns the samples of quantity, oldest first. Values in kW, kWh,
// kVA, kvar and kvarh are in W, Wh, VA, var and varh.
func (c *Connector) Samples(quantity Quantity) []Sample {
	return slices.Clone(c.series[quantity])
}

// Power returns the last active power that the open transaction drew, in W,
// and whether there is one. Without a value for all phases together, it is
// the sum of the values of L1, L2 and L3.
func (c *Connector) Power() (float64, bool) {
	if c.Transaction == nil {
		return noValue, false
	}

	const measurand = types.Measurand_MEASURAND_POWER_ACTIVE_IMPORT

	total, found := c.last(measurand, types.Phase_PHASE_UNSPECIFIED)
	if found {
		return total.Value, true
	}

	var sum float64

	for _, names := range phaseNames() {
		sample, measured := c.lastPhase(measurand, names)
		sum += sample.Value
		found = found || measured
	}

	return sum, found
}

// lastPhase returns the last sample of measurand for the first of the phase
// names that has one.
func (c *Connector) lastPhase(
	measurand types.Measurand,
	names []types.Phase,
) (Sample, bool) {
	for _, phase := range names {
		sample, found := c.last(measurand, phase)
		if found {
			return sample, true
		}
	}

	return Sample{At: time.Time{}, Value: noValue}, false
}

// StateOfCharge returns the last state of charge of the vehicle in the open
// transaction, in percent, and whether there is one.
func (c *Connector) StateOfCharge() (float64, bool) {
	return c.lastInTransaction(types.Measurand_MEASURAND_SOC)
}

// Energy returns the energy that the open transaction delivered so far, in
// Wh, and whether there is a value: the last meter value minus meterStart.
func (c *Connector) Energy() (float64, bool) {
	register, found := c.lastInTransaction(
		types.Measurand_MEASURAND_ENERGY_ACTIVE_IMPORT_REGISTER,
	)
	if !found {
		return noValue, false
	}

	return register - float64(c.Transaction.Start.GetMeterStart()), true
}

// lastInTransaction returns the last value of measurand for all phases
// together, when it was measured during the open transaction.
func (c *Connector) lastInTransaction(
	measurand types.Measurand,
) (float64, bool) {
	if c.Transaction == nil {
		return noValue, false
	}

	sample, found := c.last(measurand, types.Phase_PHASE_UNSPECIFIED)
	if !found {
		return noValue, false
	}

	return sample.Value, true
}

// last returns the newest sample of measurand and phase that was measured
// since the open transaction started. At the same time, the outlet wins
// over the other locations: it is the default of the spec.
func (c *Connector) last(
	measurand types.Measurand,
	phase types.Phase,
) (Sample, bool) {
	var (
		newest Sample
		found  bool
	)

	for _, quantity := range c.Quantities() {
		if quantity.Measurand != measurand || quantity.Phase != phase {
			continue
		}

		sample, current := c.sinceStart(quantity)
		if current && replaces(sample, newest, quantity.Location) {
			newest, found = sample, true
		}
	}

	return newest, found
}

// sinceStart returns the last sample of quantity, and whether it was
// measured since the open transaction started.
func (c *Connector) sinceStart(quantity Quantity) (Sample, bool) {
	startedAt := c.Transaction.Start.GetTimestamp().AsTime()

	for _, sample := range keepNewest(c.series[quantity], one) {
		return sample, !sample.At.Before(startedAt)
	}

	return Sample{At: startedAt, Value: noValue}, false
}

// replaces reports whether sample, measured at location, is a better last
// value than newest.
func replaces(sample, newest Sample, location types.Location) bool {
	return sample.At.After(newest.At) ||
		(sample.At.Equal(newest.At) &&
			location == types.Location_LOCATION_OUTLET)
}

// record adds the sampled values that hold a number.
func (c *Connector) record(meterValues []*types.MeterValue) {
	for _, meterValue := range meterValues {
		sampledAt := meterValue.GetTimestamp().AsTime()

		for _, sampled := range meterValue.GetSampledValue() {
			c.recordValue(sampled, sampledAt)
		}
	}
}

// recordValue adds one sampled value. SignedData is no number, and a value
// that does not parse is not shown.
func (c *Connector) recordValue(
	sampled *types.SampledValue,
	sampledAt time.Time,
) {
	if sampled.GetFormat() == types.ValueFormat_VALUE_FORMAT_SIGNED_DATA {
		return
	}

	value, err := strconv.ParseFloat(sampled.GetValue(), floatBits)
	if err != nil || math.IsNaN(value) {
		return
	}

	unit, factor := baseUnit(sampled)
	quantity := Quantity{
		Measurand: cmp.Or(
			sampled.GetMeasurand(),
			types.Measurand_MEASURAND_ENERGY_ACTIVE_IMPORT_REGISTER,
		),
		Phase: sampled.GetPhase(),
		Location: cmp.Or(
			sampled.GetLocation(),
			types.Location_LOCATION_OUTLET,
		),
		Unit: unit,
	}

	value *= factor
	if math.IsInf(value, anySign) {
		return
	}

	c.series[quantity] = insertSample(
		c.series[quantity],
		Sample{At: sampledAt, Value: value},
	)
}

// insertSample adds sample in the order of time. A Charge Point that was
// offline sends its old values later, so a sample can belong before others.
// A sample with the time of another replaces it.
func insertSample(samples []Sample, sample Sample) []Sample {
	index, found := slices.BinarySearchFunc(
		samples,
		sample,
		func(a, b Sample) int { return a.At.Compare(b.At) },
	)
	if found {
		samples[index] = sample

		return samples
	}

	samples = slices.Insert(samples, index, sample)

	return keepNewest(samples, maxSamples)
}

// baseUnit returns the unit of a sampled value without the prefix kilo, and
// the factor to it. The spec gives no unit a default but Wh, and only for
// an energy measurand (OCPP 1.6, section 7.43).
func baseUnit(sampled *types.SampledValue) (types.UnitOfMeasure, float64) {
	//nolint:exhaustive // every other unit has no prefix
	switch unit := sampled.GetUnit(); unit {
	case types.UnitOfMeasure_UNIT_OF_MEASURE_UNSPECIFIED:
		return defaultUnit(sampled.GetMeasurand()), noFactor
	case types.UnitOfMeasure_UNIT_OF_MEASURE_KW:
		return types.UnitOfMeasure_UNIT_OF_MEASURE_W, kilo
	case types.UnitOfMeasure_UNIT_OF_MEASURE_KWH:
		return types.UnitOfMeasure_UNIT_OF_MEASURE_WH, kilo
	case types.UnitOfMeasure_UNIT_OF_MEASURE_KVA:
		return types.UnitOfMeasure_UNIT_OF_MEASURE_VA, kilo
	case types.UnitOfMeasure_UNIT_OF_MEASURE_KVAR:
		return types.UnitOfMeasure_UNIT_OF_MEASURE_VAR, kilo
	case types.UnitOfMeasure_UNIT_OF_MEASURE_KVARH:
		return types.UnitOfMeasure_UNIT_OF_MEASURE_VARH, kilo
	default:
		return unit, noFactor
	}
}

// defaultUnit returns the unit of a value without one: Wh for an energy
// measurand, and UNSPECIFIED for any other.
func defaultUnit(measurand types.Measurand) types.UnitOfMeasure {
	//nolint:exhaustive // the other measurands are no energy
	switch measurand {
	case types.Measurand_MEASURAND_UNSPECIFIED,
		types.Measurand_MEASURAND_ENERGY_ACTIVE_EXPORT_REGISTER,
		types.Measurand_MEASURAND_ENERGY_ACTIVE_IMPORT_REGISTER,
		types.Measurand_MEASURAND_ENERGY_REACTIVE_EXPORT_REGISTER,
		types.Measurand_MEASURAND_ENERGY_REACTIVE_IMPORT_REGISTER,
		types.Measurand_MEASURAND_ENERGY_ACTIVE_EXPORT_INTERVAL,
		types.Measurand_MEASURAND_ENERGY_ACTIVE_IMPORT_INTERVAL,
		types.Measurand_MEASURAND_ENERGY_REACTIVE_EXPORT_INTERVAL,
		types.Measurand_MEASURAND_ENERGY_REACTIVE_IMPORT_INTERVAL:
		return types.UnitOfMeasure_UNIT_OF_MEASURE_WH
	default:
		return types.UnitOfMeasure_UNIT_OF_MEASURE_UNSPECIFIED
	}
}

// phaseNames returns, for each of the three phases, the names a Charge
// Point can give its power: the phase alone, or the phase to neutral.
func phaseNames() [][]types.Phase {
	return [][]types.Phase{
		{types.Phase_PHASE_L1, types.Phase_PHASE_L1_N},
		{types.Phase_PHASE_L2, types.Phase_PHASE_L2_N},
		{types.Phase_PHASE_L3, types.Phase_PHASE_L3_N},
	}
}

// compareQuantities orders by measurand, phase, location and unit.
func compareQuantities(a, b Quantity) int {
	return cmp.Or(
		cmp.Compare(a.Measurand, b.Measurand),
		cmp.Compare(a.Phase, b.Phase),
		cmp.Compare(a.Location, b.Location),
		cmp.Compare(a.Unit, b.Unit),
	)
}
