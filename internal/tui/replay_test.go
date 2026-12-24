//go:build !functional && !integration

package tui

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/reference-csms/fleet"
)

// rest runs the frames of the motion until everything is still.
func rest(t *testing.T, model *Model) {
	t.Helper()

	for range 10 * framesPerSecond {
		model.Update(frameMsg{})

		if !model.motion.isRunning {
			return
		}
	}

	t.Error("the motion does not come to rest")
}

// TestReplaySteps goes back and on by one event and by a minute.
func TestReplaySteps(t *testing.T) {
	t.Parallel()

	model := newTestModel(120, 40)
	press(model, "space", "[", "{", "L")
	wantTexts(t, model, "22:59:47", "space replay")

	model.Update(linkMsg{problem: nil})
	sendFleet(model)

	press(model, "space")
	wantTexts(
		t, model, "‖ engine localhost:8080  paused  22:59:47",
		"space play", "L live", "2 / 3",
	)

	// The last event is the one that closed the connection of CP003.
	press(model, "[", "[")
	wantTexts(t, model, "paused  22:58:56", "3 / 3")
	press(model, "]")
	wantTexts(t, model, "22:58:57", "2 / 3")
	press(model, "]")
	wantTexts(t, model, "live  22:59:47")

	press(model, "{")
	wantTexts(t, model, "22:58:47", "1 / 1")
	press(model, "[", "[", "{")
	wantTexts(t, model, "22:58:47", "1 / 1")
	press(model, "}")
	wantTexts(t, model, "live  22:59:47")
}

// TestReplayPlays plays the past until it reaches now.
func TestReplayPlays(t *testing.T) {
	t.Parallel()

	model := newTestModel(120, 40)
	model.Update(linkMsg{problem: nil})
	sendFleet(model)

	press(model, "{", "s", "space")
	wantTexts(t, model, "▶ engine localhost:8080  replay ×60", "space pause")

	// One step is 100 ms, so 6 seconds of the past.
	model.Update(playMsg{run: 1})
	wantTexts(t, model, "22:58:53", "1 / 1", "64%")

	press(model, "space")
	model.Update(playMsg{run: 1})
	wantTexts(t, model, "paused  22:58:53")

	press(model, "space")
	model.Update(playMsg{run: 1})
	wantTexts(t, model, "replay ×60  22:58:53")
	model.Update(playMsg{run: 2})
	wantTexts(t, model, "22:58:59", "2 / 3")

	for range 8 {
		model.Update(playMsg{run: 2})
	}

	wantTexts(t, model, "live  22:59:47")

	press(model, "space", "s", "s")
	wantTexts(t, model, "paused")
	press(model, "space")
	wantTexts(t, model, "replay ×1 ")
}

// TestReplayKeepsItsPlace gets new events, which push old ones out of the
// log, while the screens are paused.
func TestReplayKeepsItsPlace(t *testing.T) {
	t.Parallel()

	model := newTestModel(120, 40)
	model.log = fleet.NewLog(11)
	model.Update(linkMsg{problem: nil})
	sendFleet(model)

	press(model, "[")
	wantTexts(t, model, "22:58:57", "2 / 3")

	next := connected()
	send(model, "CP004", next)
	wantTexts(t, model, "22:58:57", "2 / 3")
	press(model, "[")
	wantTexts(t, model, "22:58:56", "3 / 3")

	press(model, "L")
	wantTexts(t, model, "live  22:59:47", "3 / 4")
}

// TestReplayOnOtherScreens shows the past there too, and ends for a command.
func TestReplayOnOtherScreens(t *testing.T) {
	t.Parallel()

	model := openConversation(120, 40, 3)
	last := len(model.turns())

	press(model, "[", "[")
	wantTexts(
		t, model, "paused",
		strconv.Itoa(last-1)+" of "+strconv.Itoa(last-1),
	)

	press(model, ":")
	wantTexts(t, model, "Command to ")

	if model.replay != nil {
		t.Error("the replay goes on behind the command window")
	}
}

// TestNoMessagesLeft shows a station whose messages left the log.
func TestNoMessagesLeft(t *testing.T) {
	t.Parallel()

	model := newTestModel(120, 40)
	model.log = fleet.NewLog(1)
	send(model, "CP001", connected())
	send(model, "CP002", connected())
	press(model, "3")
	wantTexts(t, model, "CP001", "no longer keeps the messages")
}

// TestMotion moves the power of the fleet to its new value.
func TestMotion(t *testing.T) {
	t.Parallel()

	model := newTestModel(120, 40)
	send(
		model, "CP001", connected(), started(2, 4183, "CARD-6"),
		metered(2, 4183, "10", "20"),
	)
	rest(t, model)
	wantTexts(t, model, "Power                  10.0 kW", "20%")

	send(model, "CP001", metered(2, 4183, "20", "40"))
	wantTexts(t, model, "Power                  10.0 kW", "20%")
	model.Update(frameMsg{})

	power := model.motion.at(fleetPower, 0)
	if power <= 10000 || power >= 20000 {
		t.Errorf("power after one frame = %v W", power)
	}

	rest(t, model)
	wantTexts(t, model, "Power                  20.0 kW", "40%")
}

// TestFlash lights the card of a station that sends an event now.
func TestFlash(t *testing.T) {
	t.Parallel()

	model := newTestModel(120, 40)
	send(model, "CP001", connected())
	rest(t, model)

	dark := model.View().Content

	// This event is as old as the clock allows.
	model.now = testNow().Add(-time.Minute)
	send(model, "CP001", booted())

	if len(model.motion.flashes) != 1 {
		t.Fatal("the event does not light the card")
	}

	if model.View().Content == dark {
		t.Error("the card looks as before")
	}

	rest(t, model)

	if len(model.motion.flashes) != 0 {
		t.Error("the light stays on")
	}
}

// TestMotionIsStill asks for no frame while nothing moves.
func TestMotionIsStill(t *testing.T) {
	t.Parallel()

	motion := newMotion()
	motion.aim("number", 5)

	if motion.next() != nil {
		t.Error("a first value asks for a frame")
	}

	motion.aim("number", 6)

	if motion.next() == nil || motion.next() != nil {
		t.Error("a new value does not ask for exactly one frame")
	}

	if got := motion.at("other", 3); math.Abs(got-3) > 0 {
		t.Errorf("at of an unknown number = %v, want its target", got)
	}
}

// TestHelp shows every key and closes on any key.
func TestHelp(t *testing.T) {
	t.Parallel()

	model := newTestModel(80, 24)
	press(model, "?")
	wantTexts(
		t, model, "Keys", "accept idTag", "minute before",
		"back to live", "measurand", "newest", "delete",
	)

	_, cmd := model.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd != nil || strings.Contains(screen(t, model), "minute before") {
		t.Error("q does not only close the window")
	}
}
