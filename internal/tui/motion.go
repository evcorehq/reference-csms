package tui

import (
	"image/color"
	"math"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/harmonica"
	"github.com/evcorehq/reference-csms/fleet"
)

// framesPerSecond is the rate of the screen while something moves.
const framesPerSecond = 30

// The names of the numbers that move.
const (
	fleetPower = "power"
	playhead   = "playhead"
)

// frameMsg tells to draw the next step of the motion.
type frameMsg struct{}

// motion moves the numbers on the screen to their new values with a spring.
// The program draws frames only while one of them moves.
type motion struct {
	spring  harmonica.Spring
	numbers map[string]*moving
	flashes map[string]*flash
	// isRunning tells that the next frame is on its way.
	isRunning bool
}

// moving is a number on its way to target.
type moving struct {
	value, velocity, target float64
}

// flash is a light in a color that goes out.
type flash struct {
	ink   color.Color
	light moving
}

func newMotion() motion {
	const speed, damping = 7, 1

	return motion{
		spring: harmonica.NewSpring(
			harmonica.FPS(framesPerSecond), speed, damping,
		),
		numbers:   map[string]*moving{},
		flashes:   map[string]*flash{},
		isRunning: false,
	}
}

// aim gives a number its new value. The first value does not move.
func (m *motion) aim(name string, target float64) {
	number, known := m.numbers[name]
	if !known {
		m.numbers[name] = &moving{
			value: target, velocity: 0, target: target,
		}

		return
	}

	number.target = target
}

// at returns where the number with this name is on its way to target.
func (m *motion) at(name string, target float64) float64 {
	number, known := m.numbers[name]
	if !known {
		return target
	}

	return number.value
}

// light starts a flash.
func (m *motion) light(name string, ink color.Color) {
	m.flashes[name] = &flash{
		ink: ink, light: moving{value: 1, velocity: 0, target: 0},
	}
}

// flash returns the color of the flash with this name, mixed with the color
// that stays after it.
func (m *motion) flash(name string, rest color.Color) color.Color {
	const steps = 16

	lit, known := m.flashes[name]
	if !known {
		return rest
	}

	mixed := lipgloss.Blend1D(steps, rest, lit.ink)
	step := int(math.Round(lit.light.value * (steps - 1)))

	return mixed[min(steps-1, max(0, step))]
}

// step moves everything by one frame.
func (m *motion) step() {
	m.isRunning = false

	for _, number := range m.numbers {
		number.step(&m.spring)
	}

	for name, lit := range m.flashes {
		lit.light.step(&m.spring)

		if lit.light.isStill() {
			delete(m.flashes, name)
		}
	}
}

// step moves the number by one frame. Close to the target, it arrives.
func (n *moving) step(spring *harmonica.Spring) {
	const share = 0.002

	n.value, n.velocity = spring.Update(n.value, n.velocity, n.target)

	near := share * max(1, math.Abs(n.target))
	if math.Abs(n.target-n.value) < near && math.Abs(n.velocity) < near {
		n.value, n.velocity = n.target, 0
	}
}

// isStill tells if the number is at its target. step sets the value to the
// target itself.
func (n *moving) isStill() bool {
	return n.value == n.target
}

// next returns the command for the next frame, or nil when nothing moves.
func (m *motion) next() tea.Cmd {
	moves := len(m.flashes) > 0
	for _, number := range m.numbers {
		moves = moves || !number.isStill()
	}

	if !moves || m.isRunning {
		return nil
	}

	m.isRunning = true

	return tea.Tick(
		time.Second/framesPerSecond,
		func(time.Time) tea.Msg { return frameMsg{} },
	)
}

// chargeOf names the state of charge at a connector.
func chargeOf(station *fleet.Station, connector *fleet.Connector) string {
	return station.ID + "/" + strconv.Itoa(int(connector.ID))
}

// animate gives the numbers that move their new values. It returns the
// command for the next frame, or nil.
func (m *Model) animate() tea.Cmd {
	var power float64

	for _, station := range m.state().Stations() {
		power += station.Power()

		for _, connector := range station.Connectors() {
			charge, known := connector.StateOfCharge()
			if known {
				m.motion.aim(chargeOf(station, connector), charge)
			}
		}
	}

	m.motion.aim(fleetPower, power)

	if m.replay != nil {
		m.motion.aim(playhead, m.playedShare())
	}

	return m.motion.next()
}
