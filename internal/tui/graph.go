package tui

import (
	"math"
	"strings"
	"time"

	"github.com/evcorehq/reference-csms/fleet"
)

// A braille character holds two columns of four dots.
const (
	dotColumns = 2
	dotRows    = 4
	// brailleBlank is the first character of the braille block.
	brailleBlank = 0x2800
)

// brailleDots returns the bit of each dot of a braille character, by column
// and by row from the bottom.
func brailleDots() [dotColumns][dotRows]rune {
	return [dotColumns][dotRows]rune{
		{0x40, 0x04, 0x02, 0x01},
		{0x80, 0x20, 0x10, 0x08},
	}
}

// resample returns count values at equal steps between from and to. A value
// holds until the next sample. Before the first sample there is none: NaN.
func resample(
	samples []fleet.Sample,
	from, until time.Time,
	count int,
) []float64 {
	values := make([]float64, count)
	step := until.Sub(from) / time.Duration(max(1, count-1))
	next := 0
	current := math.NaN()

	for index := range values {
		moment := from.Add(step * time.Duration(index))
		if index == count-1 {
			moment = until
		}

		for next < len(samples) && !samples[next].At.After(moment) {
			current = samples[next].Value
			next++
		}

		values[index] = current
	}

	return values
}

// area draws values as an area over the axis, in width by height braille
// characters. It needs two values for each character of the width. A value
// above top fills its column; one that is not above 0 leaves only the axis,
// and NaN leaves the column empty.
func area(values []float64, top float64, width, height int) []string {
	levels := make([]int, width*dotColumns)
	for index := range levels {
		levels[index] = dotLevel(values, index, top, height)
	}

	rows := make([]string, height)

	for row := range rows {
		// The dots below this row of characters.
		below := (height - 1 - row) * dotRows
		line := make([]rune, width)

		for column := range line {
			left := column * dotColumns
			line[column] = braille(levels[left]-below, levels[left+1]-below)
		}

		rows[row] = string(line)
	}

	return rows
}

// braille returns the character with left and right dots in its two
// columns, from the bottom up.
func braille(left, right int) rune {
	dots := brailleDots()
	char := rune(brailleBlank)

	for _, dot := range dots[0][:min(dotRows, max(0, left))] {
		char |= dot
	}

	for _, dot := range dots[1][:min(dotRows, max(0, right))] {
		char |= dot
	}

	return char
}

// dotLevel returns the number of dots of a value over the axis.
func dotLevel(values []float64, index int, top float64, height int) int {
	if index >= len(values) || math.IsNaN(values[index]) || top <= 0 {
		return 0
	}

	full := height * dotRows
	share := min(1, max(0, values[index]/top))

	return max(1, int(math.Round(share*float64(full))))
}

// axisTop returns the smallest round number that is not below the highest
// value: 1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6 or 8 times a power of ten.
func axisTop(values []float64) float64 {
	highest := 0.0

	for _, value := range values {
		if !math.IsNaN(value) {
			highest = max(highest, value)
		}
	}

	if highest <= 0 {
		return 1
	}

	power := math.Pow(10, math.Floor(math.Log10(highest)))

	for _, factor := range []float64{1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8} {
		if factor*power >= highest {
			return factor * power
		}
	}

	return 10 * power
}

// gauge draws a share from 0 to 1 as a bar of width cells: the filled part
// and the rest.
//
//nolint:revive // the comment names the two results
func gauge(share float64, width int) (string, string) {
	cells := int(math.Round(min(1, max(0, share)) * float64(width)))

	return strings.Repeat("━", cells), strings.Repeat("━", width-cells)
}

// axisDecimals returns the digits after the point that the labels of an
// axis need.
func axisDecimals(top float64) int {
	if top != math.Trunc(top) {
		return 1
	}

	return 0
}
