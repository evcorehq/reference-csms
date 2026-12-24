//go:build !functional && !integration

package fleet_test

import (
	"math"
	"testing"
)

// FuzzSampledValue checks the value of a SampledValue, which is the text
// that the Charge Point sent (OCPP 1.6, section 7.43). A sample is always a
// finite number, so a graph can draw it.
func FuzzSampledValue(f *testing.F) {
	for _, seed := range []string{
		"16.5", "-3", "0", "", " ", "1,5", "NaN", "Inf", "1e308", "0x1p-2",
	} {
		f.Add(seed)
	}

	f.Fuzz(checkSampledValue)
}

// checkSampledValue checks one input of FuzzSampledValue.
func checkSampledValue(t *testing.T, value string) {
	t.Helper()

	points := newFeed(keepAll)
	add(points, 1, meter(1, powerValue(value, kilowatt, 0)))

	for _, sample := range connectorOf(t, points).Samples(powerQuantity()) {
		if math.IsNaN(sample.Value) || math.IsInf(sample.Value, 0) {
			t.Fatalf("%q gives the sample %v", value, sample.Value)
		}
	}
}
