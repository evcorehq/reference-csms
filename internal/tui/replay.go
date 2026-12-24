package tui

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/reference-csms/fleet"
)

// playStep is the time between two steps of a replay that plays.
const playStep = 100 * time.Millisecond

// replay is a moment of the past. The screens show the fleet as it was
// then, while the log goes on with the events of now.
type replay struct {
	// count is the number of events of the log that happened by then, and
	// last is the id of the newest of them.
	count int
	last  string
	state *fleet.Fleet
	at    time.Time
	// speed is how many times faster than the clock it plays.
	speed     int
	isPlaying bool
	// run is the number of times that it started to play.
	run int
}

// playMsg asks for the next step of the given run.
type playMsg struct{ run int }

// state returns the fleet at the moment that the screens show.
func (m *Model) state() *fleet.Fleet {
	if m.replay != nil {
		return m.replay.state
	}

	return m.log.Now()
}

// events returns the events up to that moment, oldest first.
func (m *Model) events() []*events.Event {
	kept := m.log.Events()
	if m.replay != nil {
		return kept[:m.replay.count]
	}

	return kept
}

// moment returns the time that the screens show.
func (m *Model) moment() time.Time {
	if m.replay != nil {
		return m.replay.at
	}

	return m.now
}

// isReplayKey tells if a key belongs to the replay. In a live view, only
// the keys that go back in time do.
func (m *Model) isReplayKey(msg tea.KeyPressMsg) bool {
	if key.Matches(msg, m.keys.pause, m.keys.earlier, m.keys.minuteBack) {
		return true
	}

	return m.replay != nil && key.Matches(
		msg, m.keys.later, m.keys.minuteOn, m.keys.speed, m.keys.live,
	)
}

// pressReplay takes a key of the replay. The first one pauses the screens.
func (m *Model) pressReplay(msg tea.KeyPressMsg) tea.Cmd {
	if len(m.log.Events()) == 0 {
		return nil
	}

	if m.replay == nil {
		m.pause()

		if key.Matches(msg, m.keys.pause) {
			return nil
		}
	}

	switch {
	case key.Matches(msg, m.keys.pause):
		return m.playOrPause()
	case key.Matches(msg, m.keys.speed):
		m.replay.speed = nextSpeed(m.replay.speed)
	case key.Matches(msg, m.keys.live):
		m.goLive()
	default:
		m.stepReplay(msg)
	}

	return nil
}

// stepReplay goes to another event or by a minute.
func (m *Model) stepReplay(msg tea.KeyPressMsg) {
	switch {
	case key.Matches(msg, m.keys.earlier):
		m.showEvents(m.eventBefore())
	case key.Matches(msg, m.keys.later):
		m.showEvents(m.replay.count + 1)
	case key.Matches(msg, m.keys.minuteBack):
		m.showTime(m.replay.at.Add(-time.Minute))
	case key.Matches(msg, m.keys.minuteOn):
		m.showTime(m.replay.at.Add(time.Minute))
	default:
	}
}

// pause stops the screens at this moment.
func (m *Model) pause() {
	const speed = 10

	count := len(m.log.Events())
	m.replay = &replay{
		count: count, last: m.log.LastEventID(), state: m.log.At(count),
		at: m.now, speed: speed, isPlaying: false, run: 0,
	}
}

// goLive ends the replay.
func (m *Model) goLive() {
	if m.replay == nil {
		return
	}

	m.replay = nil
	delete(m.motion.numbers, playhead)
	m.keepSelection()
}

// nextSpeed returns the speed after this one: 1, 10 and 60 times.
func nextSpeed(speed int) int {
	speeds := []int{1, 10, 60}

	return speeds[(slices.Index(speeds, speed)+1)%len(speeds)]
}

// eventBefore returns the number of the newest event before the moment of
// the replay.
func (m *Model) eventBefore() int {
	count := m.replay.count
	if count > 0 && m.log.Events()[count-1].GetReceivedAt().AsTime().
		Before(m.replay.at) {
		return count
	}

	return count - 1
}

// showEvents shows the moment of the event with the given number. After the
// newest one, the screens are live again.
func (m *Model) showEvents(count int) {
	kept := m.log.Events()

	switch {
	case count > len(kept):
		m.goLive()
	case count > 0:
		m.seek(count, kept[count-1].GetReceivedAt().AsTime())
	default:
	}
}

// showTime shows the given moment, from the first event until now.
func (m *Model) showTime(moment time.Time) {
	kept := m.log.Events()
	first := kept[0].GetReceivedAt().AsTime()

	if !moment.Before(m.now) {
		m.goLive()

		return
	}

	if moment.Before(first) {
		moment = first
	}

	m.seek(happened(kept, moment), moment)
}

// happened returns the number of events up to the given moment.
func happened(kept []*events.Event, moment time.Time) int {
	later := slices.IndexFunc(kept, func(event *events.Event) bool {
		return event.GetReceivedAt().AsTime().After(moment)
	})
	if later < 0 {
		return len(kept)
	}

	return later
}

// seek jumps to a moment and to the number of events until then.
func (m *Model) seek(count int, moment time.Time) {
	m.replay.state = m.log.At(count)
	m.replay.at = moment
	m.setCount(count)
}

// setCount records how many events of the log happened by the moment of the
// replay.
func (m *Model) setCount(count int) {
	m.replay.count, m.replay.last = count, ""
	if count > 0 {
		m.replay.last = m.log.Events()[count-1].GetEventId()
	}
}

// followLog finds the place of the replay in the log again. A new event can
// push the oldest one out of the log.
func (m *Model) followLog() {
	m.replay.count = 1 + slices.IndexFunc(
		m.log.Events(), func(event *events.Event) bool {
			return event.GetEventId() == m.replay.last
		},
	)
}

// playOrPause starts or stops the clock of the replay.
func (m *Model) playOrPause() tea.Cmd {
	m.replay.isPlaying = !m.replay.isPlaying
	if !m.replay.isPlaying {
		return nil
	}

	m.replay.run++

	return m.nextStep()
}

// nextStep waits for the next step of the replay.
func (m *Model) nextStep() tea.Cmd {
	next := playMsg{run: m.replay.run}

	return tea.Tick(playStep, func(time.Time) tea.Msg { return next })
}

// play moves the replay by one step. When it reaches now, the screens are
// live again.
func (m *Model) play(msg playMsg) tea.Cmd {
	shown := m.replay
	if shown == nil || !shown.isPlaying || shown.run != msg.run {
		return nil
	}

	shown.at = shown.at.Add(playStep * time.Duration(shown.speed))
	if !shown.at.Before(m.now) {
		m.goLive()

		return nil
	}

	kept := m.log.Events()
	count := max(shown.count, happened(kept, shown.at))

	for _, event := range kept[shown.count:count] {
		shown.state.Apply(event)
		m.flash(event)
	}

	m.setCount(count)

	return m.nextStep()
}

// flash lights the card of the station that sent event, in the color of the
// event.
func (m *Model) flash(event *events.Event) {
	m.motion.light(event.GetStationId(), m.colors.summarize(event).ink)
}

// text returns the state of the replay for the header.
func (r *replay) text(colors *theme, about string) string {
	if !r.isPlaying {
		return paint(colors.waiting, "‖") + about +
			paintBold(colors.waiting, "paused")
	}

	return paint(colors.accent, "▶") + about +
		paintBold(colors.accent, "replay ×"+strconv.Itoa(r.speed))
}

// playedShare returns the place of the replay between the first event and
// now, from 0 to 1.
func (m *Model) playedShare() float64 {
	first := m.log.Events()[0].GetReceivedAt().AsTime()

	return min(1, max(0, float64(m.replay.at.Sub(first))/
		float64(max(1, m.now.Sub(first)))))
}

// timeline draws the replay in one line: the events over time, the moment
// that the screens show, and the keys.
func (m *Model) timeline(width int) string {
	hint := m.keyHint
	does := "play"

	if m.replay.isPlaying {
		does = "pause"
	}

	keys := " " + strings.Join([]string{
		hint("space", does), hint("[ ]", "event"), hint("{ }", "minute"),
		hint("s", "speed"), hint("L", "live"),
	}, "  ") + " "
	columns := max(1, width-lipgloss.Width(keys))
	drawn := []rune(m.traffic(columns))
	place := int(
		m.motion.at(playhead, m.playedShare()) * float64(columns-1),
	)
	place = min(columns-1, max(0, place))

	return paint(m.colors.accent, string(drawn[:place])) +
		paintBold(m.colors.text, "┃") +
		paint(m.colors.line, string(drawn[place+1:])) + keys
}

// traffic draws the number of events over the time of the log, in one line.
// It draws the square roots, so that a burst does not hide the rest.
func (m *Model) traffic(columns int) string {
	kept := m.log.Events()
	first := kept[0].GetReceivedAt().AsTime()
	whole := max(1, m.now.Sub(first))
	counts := make([]float64, columns*dotColumns)

	for _, event := range kept {
		share := float64(event.GetReceivedAt().AsTime().Sub(first)) /
			float64(whole)
		place := int(share * float64(len(counts)))
		counts[min(len(counts)-1, max(0, place))]++
	}

	for index, count := range counts {
		counts[index] = math.Sqrt(count)
	}

	return area(counts, slices.Max(counts), columns, 1)[0]
}
