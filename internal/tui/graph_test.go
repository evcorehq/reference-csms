//go:build !functional && !integration

package tui

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/evcorehq/reference-csms/fleet"
)

func TestResample(t *testing.T) {
	t.Parallel()

	from := time.Date(2026, time.December, 24, 22, 0, 0, 0, time.UTC)
	samples := []fleet.Sample{
		{At: from.Add(time.Minute), Value: 7},
		{At: from.Add(3 * time.Minute), Value: 11},
	}

	got := resample(samples, from, from.Add(4*time.Minute), 5)
	if !math.IsNaN(got[0]) {
		t.Errorf("before the first sample = %v, want NaN", got[0])
	}

	if want := []float64{7, 7, 11, 11}; !slices.Equal(got[1:], want) {
		t.Errorf("resample = %v, want NaN and %v", got, want)
	}
}

func TestArea(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		values []float64
		want   []string
	}{
		"full":            {[]float64{8, 8}, []string{"⣿", "⣿"}},
		"half":            {[]float64{4, 4}, []string{"⠀", "⣿"}},
		"steps":           {[]float64{1, 6}, []string{"⢠", "⣸"}},
		"zero is an axis": {[]float64{0, 0}, []string{"⠀", "⣀"}},
		"no value":        {[]float64{math.NaN()}, []string{"⠀", "⠀"}},
		"above the top":   {[]float64{99, 99}, []string{"⣿", "⣿"}},
	}

	for name, test := range tests {
		got := area(test.values, 8, 1, 2)
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: area = %q, want %q", name, got, test.want)
		}
	}
}

func TestAxisTop(t *testing.T) {
	t.Parallel()

	tests := []struct{ highest, want float64 }{
		{0, 1},
		{58400, 60000},
		{60000, 60000},
		{7100, 8000},
		{11040, 12000},
		{8100, 10000},
		{99000, 100000},
	}

	for _, test := range tests {
		got := axisTop([]float64{math.NaN(), test.highest})
		if got != test.want {
			t.Errorf("axisTop(%v) = %v, want %v", test.highest, got, test.want)
		}
	}

	if axisDecimals(1.2) != 1 || axisDecimals(60) != 0 {
		t.Error("axisDecimals: want 1 for 1.2 and 0 for 60")
	}
}

func TestGauge(t *testing.T) {
	t.Parallel()

	tests := map[float64]int{-1: 0, 0: 0, 0.5: 5, 1: 10, 2: 10}

	for share, want := range tests {
		filled, rest := gauge(share, 10)
		if len([]rune(filled)) != want || len([]rune(filled+rest)) != 10 {
			t.Errorf("gauge(%v) = %q and %q", share, filled, rest)
		}
	}
}
