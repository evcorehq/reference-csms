package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
)

// replacement stands for a character that the terminal must not get.
const replacement = '\uFFFD'

// clean returns text without the characters that change the terminal and do
// not show: control characters, escape sequences, and the format
// characters that reorder a line. Each one becomes a replacement character.
func clean(text string) string {
	return strings.Map(func(letter rune) rune {
		if !unicode.IsPrint(letter) {
			return replacement
		}

		return letter
	}, text)
}

// fit returns one line of text that is exactly width cells wide: it cuts a
// longer line and fills a shorter one with spaces.
func fit(line string, width int) string {
	if width <= 0 {
		return ""
	}

	line = lipgloss.NewStyle().Inline(true).MaxWidth(width).Render(line)

	return line + strings.Repeat(" ", max(0, width-lipgloss.Width(line)))
}

// spread returns a line of width cells with left at its start and right at
// its end. When both do not fit, right stays whole.
func spread(left, right string, width int) string {
	room := width - lipgloss.Width(right)
	if room <= 0 {
		return fit(right, width)
	}

	return fit(left, room) + right
}

// number returns value with at most decimals digits after the point.
func number(value float64, decimals int) string {
	return strconv.FormatFloat(value, 'f', decimals, 64)
}

// kilowatts returns a power in W as kW.
func kilowatts(watts float64) string {
	return number(watts/kilo, 1) + " kW"
}

// kilo is the factor of kW.
const kilo = 1000

// lasted returns a duration as minutes and seconds, with hours before them
// when there are any: "45:00" or "1:02:03".
func lasted(duration time.Duration) string {
	const sixty = 60

	seconds := int(max(0, duration) / time.Second)
	text := fmt.Sprintf("%02d:%02d", seconds/sixty%sixty, seconds%sixty)

	if hours := seconds / (sixty * sixty); hours > 0 {
		return strconv.Itoa(hours) + ":" + text
	}

	return text
}

// clock returns the local time of day of at.
func clock(at time.Time) string {
	//nolint:gosmopolitan // the user reads the time of their own clock
	return at.Local().Format(time.TimeOnly)
}

// ago returns how long before now a moment was, in its largest unit.
func ago(at, now time.Time) string {
	const day = 24 * time.Hour

	elapsed := max(0, now.Sub(at))

	switch {
	case elapsed < time.Minute:
		return strconv.Itoa(int(elapsed/time.Second)) + " s ago"
	case elapsed < time.Hour:
		return strconv.Itoa(int(elapsed/time.Minute)) + " min ago"
	case elapsed < day:
		return strconv.Itoa(int(elapsed/time.Hour)) + " h ago"
	default:
		return strconv.Itoa(int(elapsed/day)) + " d ago"
	}
}
