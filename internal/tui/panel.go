package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// panel is a box with a title in its top border.
type panel struct {
	title string
	// note stands at the right of the top border, when it fits.
	note   string
	border color.Color
	lines  []string
}

// frame is the width of the left and right borders and their padding, and
// the height of the top and bottom borders.
const (
	frameWidth  = 4
	frameHeight = 2
)

// render draws the panel. It cuts the lines that do not fit and fills the
// missing ones, so the result is always width by height cells.
func (p panel) render(colors *theme, width, height int) string {
	if width < frameWidth || height < frameHeight {
		return blank(width, height)
	}

	border := lipgloss.NewStyle().Foreground(p.border)
	side := border.Render("│")
	rows := make([]string, 0, height)
	rows = append(rows, p.top(colors, border, width))

	for index := range height - frameHeight {
		line := ""
		if index < len(p.lines) {
			line = p.lines[index]
		}

		rows = append(
			rows,
			side+" "+fit(line, width-frameWidth)+" "+side,
		)
	}

	rows = append(
		rows,
		border.Render("╰"+strings.Repeat("─", width-frameHeight)+"╯"),
	)

	return strings.Join(rows, "\n")
}

// top returns the top border with the title and the note in it.
func (p panel) top(colors *theme, border lipgloss.Style, width int) string {
	// The two corners, a line beside each, and the spaces of the title.
	const around = 6

	title := lipgloss.NewStyle().Inline(true).
		MaxWidth(max(0, width-around)).Render(p.title)
	left := border.Render("╭─")
	right := border.Render("─╮")

	if title != "" {
		left += " " + colors.strong.Render(title) + " "
	}

	if p.note != "" {
		note := " " + colors.faint.Render(p.note) + " "
		if lipgloss.Width(left+note+right) < width {
			right = note + right
		}
	}

	filler := max(0, width-lipgloss.Width(left)-lipgloss.Width(right))

	return left + border.Render(strings.Repeat("─", filler)) + right
}

// blank returns width by height spaces.
func blank(width, height int) string {
	rows := make([]string, max(0, height))
	for index := range rows {
		rows[index] = strings.Repeat(" ", max(0, width))
	}

	return strings.Join(rows, "\n")
}

// highlight returns block with background behind every cell that has none.
func highlight(block string, background color.Color) string {
	width, height := lipgloss.Size(block)
	canvas := lipgloss.NewCanvas(width, height)
	canvas.Compose(lipgloss.NewLayer(block))

	for row := range height {
		for column := range width {
			cell := canvas.CellAt(column, row)
			if cell != nil && cell.Style.Bg == nil {
				cell.Style.Bg = background
			}
		}
	}

	return canvas.Render()
}
