//go:build !unit && !integration

package tui

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/reference-csms/token"
	"github.com/evcorehq/reference-csms/tokenapi"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// withTable returns a model whose operator API is the real token API.
func withTable(t *testing.T, tokens map[token.ID]token.Status) *Model {
	t.Helper()

	store := new(token.MemoryStore)

	for tokenID, status := range tokens {
		err := store.Put(
			t.Context(),
			token.Token{
				ID:      tokenID,
				Status:  status,
				GroupID: "",
				Account: token.Account{},
			},
		)
		if err != nil {
			t.Fatalf("Put = %v", err)
		}
	}

	return withAPI(t, tokenapi.NewHandler(store).ServeHTTP)
}

// refuse sends a transaction that the Decider did not accept.
func refuse(model *Model, eventID, idTag string) {
	model.Update(eventsMsg{{
		EventId: eventID, StationId: "CP 1",
		ReceivedAt: timestamppb.New(time.Now()),
		Body: &events.Event_StartTransaction{
			StartTransaction: &events.StartTransaction{
				IdTag: idTag,
				IdTagInfo: &types.IdTagInfo{
					Status: types.
						AuthorizationStatus_AUTHORIZATION_STATUS_INVALID,
				},
			},
		},
	}})
}

// hides fails for each text that the screen shows.
func hides(t *testing.T, model *Model, texts ...string) {
	t.Helper()

	content := colorCodes.ReplaceAllString(model.View().Content, "")
	for _, text := range texts {
		if strings.Contains(content, text) {
			t.Errorf("the screen shows %q:\n%s", text, content)
		}
	}
}

// TestTokens adds, changes and deletes a token.
func TestTokens(t *testing.T) {
	t.Parallel()

	model := withTable(t, map[token.ID]token.Status{
		"CARD-4": token.StatusAccepted, "CARD-5": token.StatusExpired,
	})

	play(model, typed("4")...)
	shows(t, model, "▸ CARD-4", "Accepted", "CARD-5", "Expired")

	play(model, typed("nCARD/2")...)
	shows(t, model, "New token", "idTag", "Status", "Save")
	play(
		model, named(tea.KeyEnter), named(tea.KeyDown),
		named(tea.KeyEnter), named(tea.KeyEnter),
	)
	shows(t, model, "▸ CARD/2", "Blocked")

	play(model, named(tea.KeyEnter))
	shows(t, model, "Change token CARD/2", "▸ Blocked")
	play(
		model, named(tea.KeyUp), named(tea.KeyEnter), named(tea.KeyEnter),
	)
	hides(t, model, "Blocked", "Change token")

	play(model, typed("d")...)
	shows(t, model, "Delete token CARD/2")
	play(model, named(tea.KeyEnter))
	shows(t, model, "CARD/2")

	play(model, typed("d")...)
	play(model, named(tea.KeyLeft), named(tea.KeyEnter))
	hides(t, model, "CARD/2")
	shows(t, model, "▸ CARD-4")

	play(model, named(tea.KeyDown), named(tea.KeyDown))
	shows(t, model, "▸ CARD-5")
	play(model, named(tea.KeyUp))
	shows(t, model, "▸ CARD-4")
	play(model, named(tea.KeyEscape))
	hides(t, model, "Refused idTags")
}

// TestTokenIDRefused keeps the form open for an idTag the table can't hold.
func TestTokenIDRefused(t *testing.T) {
	t.Parallel()

	model := withTable(t, nil)

	play(model, typed("4n")...)
	play(model, named(tea.KeyEnter))
	shows(t, model, "New token", "token: empty id")
	play(model, named(tea.KeyEscape))
	hides(t, model, "New token")
}

// TestAcceptRefused accepts the idTag of a refused transaction from another
// screen.
func TestAcceptRefused(t *testing.T) {
	t.Parallel()

	for _, screen := range []string{"1", "2", "3", "4"} {
		model := withTable(t, nil)

		play(model, typed(screen+"a")...)
		hides(t, model, "Accept idTag")

		refuse(model, "2", "card-8")
		refuse(model, "3", "CARD-9")
		refuse(model, "4", "card-9")

		play(model, typed("a")...)
		shows(t, model, "Accept idTag card-9", "▸ Accepted")
		play(model, named(tea.KeyEnter), named(tea.KeyEnter))
		shows(
			t, model, "▸ card-9", "Accepted", "CP 1", "Refused idTags",
			"card-8  Invalid",
		)
		hides(t, model, "card-9  Invalid", "CARD-9  Invalid")
	}
}

// TestTokensProblem shows why the API failed and keeps the old table.
func TestTokensProblem(t *testing.T) {
	t.Parallel()

	var methods []string

	model := withAPI(t, func(
		writer http.ResponseWriter, request *http.Request,
	) {
		methods = append(methods, request.Method)

		if request.Method == http.MethodPut {
			writer.WriteHeader(http.StatusInternalServerError)

			_, _ = writer.Write([]byte(`{"error":"no database"}`))

			return
		}

		_, _ = writer.Write([]byte(`[{"id":"CARD-4","status":"Invalid"}]`))
	})

	play(model, typed("4")...)
	play(
		model, named(tea.KeyEnter), named(tea.KeyEnter),
		named(tea.KeyEnter),
	)
	shows(t, model, "✕ ", "no database", "CARD-4", "Invalid")

	want := []string{http.MethodGet, http.MethodPut}
	if !slices.Equal(methods, want) {
		t.Errorf("requests = %v, want %v", methods, want)
	}

	// The next key reads the table once it is old.
	model.now = model.now.Add(tokensMaxAge)
	play(model, named(tea.KeyDown))
	hides(t, model, "no database")
}

// TestTokensNotATable shows an answer that is not a token table.
func TestTokensNotATable(t *testing.T) {
	t.Parallel()

	model := withAPI(t, func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("<html>"))
	})

	play(model, typed("4")...)
	shows(t, model, "✕ token table: ")
}
