package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
	"github.com/evcorehq/ocppapi/ocpp16/types"
)

// theme holds the colors of the screens. Every status also has a symbol and
// its spec name, so color is never the only signal.
type theme struct {
	text, dim, line, accent, bar, selected   color.Color
	available, charging, waiting, suspended  color.Color
	faulted, off                             color.Color
	strong, plain, faint, title, key, active lipgloss.Style
}

// newTheme returns the colors for a dark or a light terminal.
func newTheme(isDark bool) theme {
	pick := lipgloss.LightDark(isDark)
	hex := func(light, dark string) color.Color {
		return pick(lipgloss.Color(light), lipgloss.Color(dark))
	}

	colors := theme{
		text:      hex("#1b2333", "#d5dcea"),
		dim:       hex("#5b667c", "#7f8ca6"),
		line:      hex("#b9c2d3", "#33405a"),
		accent:    hex("#00707c", "#5fd7e0"),
		bar:       hex("#e8ecf4", "#141c2b"),
		selected:  hex("#dbe6fb", "#22304a"),
		available: hex("#0f7a55", "#2fa57c"),
		charging:  hex("#1f63d6", "#4c9dff"),
		waiting:   hex("#8f5d00", "#c98f2b"),
		suspended: hex("#a03a92", "#d873c9"),
		faulted:   hex("#c02a29", "#e5504f"),
		off:       hex("#77829a", "#66728a"),
		strong:    lipgloss.NewStyle(),
		plain:     lipgloss.NewStyle(),
		faint:     lipgloss.NewStyle(),
		title:     lipgloss.NewStyle(),
		key:       lipgloss.NewStyle(),
		active:    lipgloss.NewStyle(),
	}

	colors.plain = colors.plain.Foreground(colors.text)
	colors.strong = colors.plain.Bold(true)
	colors.faint = colors.faint.Foreground(colors.dim)
	colors.title = colors.title.Foreground(colors.accent).Bold(true)
	colors.key = colors.title
	colors.active = colors.active.Bold(true).
		Foreground(colors.bar).Background(colors.accent)

	return colors
}

// paint returns text in a color.
func paint(ink color.Color, text string) string {
	return lipgloss.NewStyle().Foreground(ink).Render(text)
}

// paintBold returns bold text in a color.
func paintBold(ink color.Color, text string) string {
	return lipgloss.NewStyle().Foreground(ink).Bold(true).Render(text)
}

// look is the symbol and the color of a connector status.
type look struct {
	symbol string
	ink    color.Color
}

// status returns the symbol and the color of a connector status (OCPP 1.6,
// section 7.7).
func (t *theme) status(status types.ChargePointStatus) (string, color.Color) {
	looks := map[types.ChargePointStatus]look{
		types.ChargePointStatus_CHARGE_POINT_STATUS_AVAILABLE: {
			"○", t.available,
		},
		types.ChargePointStatus_CHARGE_POINT_STATUS_PREPARING: {
			"◐", t.waiting,
		},
		types.ChargePointStatus_CHARGE_POINT_STATUS_CHARGING: {
			"▶", t.charging,
		},
		types.ChargePointStatus_CHARGE_POINT_STATUS_SUSPENDED_EVSE: {
			"‖", t.suspended,
		},
		types.ChargePointStatus_CHARGE_POINT_STATUS_SUSPENDED_EV: {
			"‖", t.suspended,
		},
		types.ChargePointStatus_CHARGE_POINT_STATUS_FINISHING: {
			"◑", t.waiting,
		},
		types.ChargePointStatus_CHARGE_POINT_STATUS_RESERVED: {
			"◆", t.suspended,
		},
		types.ChargePointStatus_CHARGE_POINT_STATUS_UNAVAILABLE: {
			"–", t.off,
		},
		types.ChargePointStatus_CHARGE_POINT_STATUS_FAULTED: {
			"✕", t.faulted,
		},
	}

	found, known := looks[status]
	if !known {
		return "?", t.off
	}

	return found.symbol, found.ink
}
