//go:build !unit && !integration

package tui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
)

// colorCodes matches the sequences that set colors.
var colorCodes = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// withAPI returns a model with one connected station, whose commands go to
// handler.
func withAPI(t *testing.T, handler http.HandlerFunc) *Model {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	model := NewModel(
		NewStream(nil),
		NewOperator(strings.TrimPrefix(server.URL, "http://")),
		"localhost:8080", time.Now(),
	)
	model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	model.Update(eventsMsg{{
		EventId: "1", StationId: "CP 1",
		Body: &events.Event_Connected{Connected: &events.Connected{}},
	}})

	return model
}

// play sends keys to the model and gives it the messages that follow, as
// the program does. It leaves out the timers of the cursors.
func play(model *Model, keys ...tea.KeyPressMsg) {
	for _, pressed := range keys {
		_, cmd := model.Update(pressed)
		settle(model, cmd)
	}
}

// settle runs cmd and all that follows from it.
func settle(model *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}

	done := make(chan tea.Msg, 1)

	go func() { done <- cmd() }()

	var msg tea.Msg

	select {
	case msg = <-done:
	case <-time.After(200 * time.Millisecond):
		// A cursor waits to blink.
		return
	}

	if batch, isBatch := msg.(tea.BatchMsg); isBatch {
		for _, each := range batch {
			settle(model, each)
		}

		return
	}

	_, next := model.Update(msg)
	settle(model, next)
}

// typed returns the keys of a text.
func typed(text string) []tea.KeyPressMsg {
	keys := make([]tea.KeyPressMsg, 0, len(text))
	for _, letter := range text {
		keys = append(
			keys, tea.KeyPressMsg{Code: letter, Text: string(letter)},
		)
	}

	return keys
}

// named returns a key without a text.
func named(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

// shows fails for each text that the screen does not show.
func shows(t *testing.T, model *Model, texts ...string) {
	t.Helper()

	content := colorCodes.ReplaceAllString(model.View().Content, "")
	for _, text := range texts {
		if !strings.Contains(content, text) {
			t.Errorf("the screen does not show %q:\n%s", text, content)
		}
	}
}

// TestCommand sends a RemoteStartTransaction from the first key to the
// answer, and finds it in the conversation.
func TestCommand(t *testing.T) {
	t.Parallel()

	received := make(chan string, 1)
	model := withAPI(t, func(
		writer http.ResponseWriter, request *http.Request,
	) {
		body, _ := io.ReadAll(request.Body)
		received <- request.Method + " " + request.RequestURI + " " +
			string(body)

		_, _ = io.WriteString(writer, `{"status":"Accepted"}`)
	})

	play(model, typed(":remotesta")...)
	shows(t, model, "Command to CP 1", "▸ RemoteStartTransaction")
	play(model, named(tea.KeyEnter))
	shows(
		t, model, "OCPP 1.6 section 5.11",
		"connectorId  integer, optional", "idTag  text",
	)

	play(model, named(tea.KeyEnter))
	play(model, typed("CARD-1")...)
	shows(t, model, `"idTag": "CARD-1"`)
	play(
		model, named(tea.KeyEnter), named(tea.KeyEnter),
		named(tea.KeyEnter),
	)

	want := `POST /stations/CP%201/commands/RemoteStartTransaction ` +
		`{"idTag":"CARD-1"}`
	if got := <-received; got != want {
		t.Errorf("request = %s, want %s", got, want)
	}

	shows(t, model, "RemoteStartTransaction.conf", `"status": "Accepted"`)

	play(model, named(tea.KeyEscape), named(tea.KeyEscape))
	play(model, typed("3")...)
	shows(
		t, model, "◀─", "─ RemoteStartTransaction ─",
		`╌ {"status":"Accepted"} ╌`, "▶│", "section 5.11",
	)
}

// TestCommandRefused shows the reason of the API.
func TestCommandRefused(t *testing.T) {
	t.Parallel()

	model := withAPI(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)

		_, _ = io.WriteString(writer, `{"error":"no connection"}`)
	})

	play(model, typed(":reset")...)
	play(model, named(tea.KeyEnter))
	shows(t, model, "type  one of", "Hard", "Soft")
	play(
		model, named(tea.KeyDown), named(tea.KeyEnter), named(tea.KeyEnter),
	)
	shows(
		t, model, `"type": "Soft"`, "No .conf",
		"503 Service Unavailable: no connection",
	)

	play(model, named(tea.KeyEnter), named(tea.KeyEscape))
	play(model, typed("3")...)
	shows(t, model, "╌ no .conf ╌")
}

// TestCommandNotSent goes back from a form without a request.
func TestCommandNotSent(t *testing.T) {
	t.Parallel()

	model := withAPI(t, func(http.ResponseWriter, *http.Request) {
		t.Error("the program sent a command")
	})

	play(model, typed(":clear")...)
	play(model, named(tea.KeyEnter))
	shows(t, model, "Send ClearCache to CP 1?")
	play(model, named(tea.KeyRight), named(tea.KeyEnter))
	shows(t, model, "Type to find an operation.")

	play(model, named(tea.KeyEnter), named(tea.KeyEscape))
	shows(t, model, "Type to find an operation.")
	play(model, typed("x")...)
	play(model, named(tea.KeyEnter), named(tea.KeyDown), named(tea.KeyUp))
	play(model, named(tea.KeyEscape))
	shows(t, model, "Fleet power")
}

// TestOperatorFailures checks the errors of the client itself.
func TestOperatorFailures(t *testing.T) {
	t.Parallel()

	// Port 1 on the loopback address refuses the connection at once.
	for _, address := range []string{"127.0.0.1:1", "%zz"} {
		_, err := NewOperator(address).command("CP001", "Reset", "{}")
		if err == nil {
			t.Errorf("command to %s: error = nil", address)
		}
	}

	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			// The body is shorter than this, so reading it fails.
			writer.Header().Set("Content-Length", "10")

			_, _ = io.WriteString(writer, "{}")
		},
	))
	t.Cleanup(server.Close)

	operator := NewOperator(strings.TrimPrefix(server.URL, "http://"))

	_, err := operator.command("CP001", "Reset", "{}")
	if err == nil {
		t.Error("an answer that breaks off: error = nil")
	}
}
