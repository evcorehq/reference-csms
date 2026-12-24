package tui

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
)

// fieldNameWidth is the width of the names in a decoded message.
const fieldNameWidth = 17

// quoteKey names a drawn quote of the spec.
type quoteKey struct {
	message string
	width   int
}

// messagePanel shows a message with every field, and what the spec says
// about it. For folded messages, it shows the first one.
func (m *Model) messagePanel(shown turn, width, height int) string {
	if shown.command != nil {
		return m.scrolled(panel{
			title:  shown.command.action,
			note:   "section " + commandSection(shown.command.action),
			border: m.colors.accent,
			lines:  m.commandLines(shown.command, width-frameWidth),
		}, width, height)
	}

	event := shown.events[0]
	name := m.colors.summarize(event).name
	spec := specOf(name)
	inner := width - frameWidth
	lines := m.decoded(event, name, inner)
	note := ""

	if spec.section != "" {
		note = "OCPP 1.6 section " + spec.request

		lines = append(lines, "", spread(
			m.colors.title.Render("What the spec says"),
			m.colors.faint.Render("section "+spec.section), inner,
		))
		lines = append(
			lines, strings.Split(m.quote(name, inner), "\n")...,
		)
		lines = append(
			lines, "",
			m.colors.key.Hyperlink(spec.url()).Render("Read the section"),
			m.colors.faint.Render("© Open Charge Alliance, bold added"),
		)
	}

	return m.scrolled(panel{
		title: name, note: note, border: m.colors.accent, lines: lines,
	}, width, height)
}

// scrolled draws a panel from the line that the user scrolled to.
func (m *Model) scrolled(drawn panel, width, height int) string {
	hidden := max(0, len(drawn.lines)-(height-frameHeight))
	m.talk.offset = min(m.talk.offset, hidden)
	drawn.lines = drawn.lines[m.talk.offset:]

	return drawn.render(&m.colors, width, height)
}

// decoded returns the fields of the request and of the answer.
func (m *Model) decoded(event *events.Event, name string, width int) []string {
	message := event.ProtoReflect()

	body := message.WhichOneof(message.Descriptor().Oneofs().Get(0))
	if body == nil {
		return nil
	}

	request, answer := splitFields(
		name, messageFields(message.Get(body).Message(), 0),
	)

	if specOf(name).section == "" {
		return m.fieldRows(request, width)
	}

	lines := append(
		[]string{m.colors.title.Render(name + ".req")},
		m.fieldRows(request, width)...,
	)
	lines = append(lines, "", m.colors.title.Render(name+".conf"))

	if len(answer) == 0 {
		return append(lines, m.colors.faint.Render("No fields"))
	}

	return append(lines, m.fieldRows(answer, width)...)
}

// splitFields returns the fields of the .req and those of the .conf. The
// fields inside another one go with it.
//
//nolint:revive // the comment names the two results
func splitFields(message string, all []field) ([]field, []field) {
	var request, answer []field

	inAnswer := false

	for _, each := range all {
		if each.depth == 0 {
			each.name, inAnswer = answerField(message, each.name)
		}

		if inAnswer {
			answer = append(answer, each)
		} else {
			request = append(request, each)
		}
	}

	return request, answer
}

// fieldRows draws fields. A value that does not fit goes on in the next
// lines.
func (m *Model) fieldRows(fields []field, width int) []string {
	lines := make([]string, 0, len(fields))

	for _, each := range fields {
		style := m.colors.plain
		if each.missing {
			style = m.colors.faint
		}

		label := strings.Repeat("  ", each.depth) + each.name + " "
		labelWidth := max(fieldNameWidth, lipgloss.Width(label))
		value := lipgloss.Wrap(each.value, max(1, width-labelWidth), " ")
		row := lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.colors.faint.Render(fit(label, labelWidth)),
			style.Render(value),
		)

		lines = append(lines, strings.Split(row, "\n")...)
	}

	return lines
}

// quote draws a quote of the spec, with the words of RFC 2119 in bold.
func (m *Model) quote(message string, width int) string {
	name := quoteKey{message: message, width: width}

	drawn, known := m.talk.quotes[name]
	if known {
		return drawn
	}

	markdown := quoteOf(message)
	drawn = markdown

	renderer, err := glamour.NewTermRenderer(
		glamour.WithStyles(m.quoteStyle()), glamour.WithWordWrap(width),
	)
	if err == nil {
		drawn, err = renderer.Render(withStrongKeywords(markdown))
	}

	// The styles and the quotes are part of the program, so this does not
	// happen; the plain text is still right.
	if err != nil {
		drawn = lipgloss.Wrap(markdown, width, " ")
	}

	drawn = strings.Trim(drawn, "\n")
	m.talk.quotes[name] = drawn

	return drawn
}

// quoteStyle returns the Glamour style with the colors of the theme.
func (m *Model) quoteStyle() ansi.StyleConfig {
	noMargin := uint(0)
	text, strong := hexColor(m.colors.text), hexColor(m.colors.accent)
	isStyled := true
	style := styles.ASCIIStyleConfig

	style.Document.Margin = &noMargin
	style.Document.BlockPrefix = ""
	style.Document.BlockSuffix = ""
	style.Document.Color = &text
	style.Strong.Bold = &isStyled
	style.Strong.Color = &strong
	style.Strong.BlockPrefix, style.Strong.BlockSuffix = "", ""
	style.Emph.Italic = &isStyled
	style.Emph.BlockPrefix, style.Emph.BlockSuffix = "", ""

	return style
}

// hexColor returns a color as Glamour takes it.
func hexColor(ink color.Color) string {
	const shift = 8

	red, green, blue, _ := ink.RGBA()

	return fmt.Sprintf("#%02x%02x%02x", red>>shift, green>>shift, blue>>shift)
}
