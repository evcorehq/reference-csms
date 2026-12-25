package tokenapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/evcorehq/reference-csms/internal/accounts"
	"github.com/evcorehq/reference-csms/internal/httpjson"
	"github.com/evcorehq/reference-csms/token"
)

// Token is a token as the API reads and writes it in JSON.
type Token struct {
	// ID is the identifier the driver presents.
	ID string `json:"id"`
	// Status is the authorization status: Accepted, Blocked, Expired or
	// Invalid.
	Status string `json:"status"`
	// GroupID is the group of the token, or empty.
	GroupID string `json:"groupId,omitempty"`
	// Balance is the money on a prepaid card, or empty. Only OCPP 2.1 uses it
	// and the two members below.
	Balance json.Number `json:"balance,omitempty"`
	// Tariff is the TariffType of the driver, as the spec writes it.
	Tariff json.RawMessage `json:"tariff,omitempty"`
	// EnergyTransfer holds the energy transfers that the driver may use
	// (EnergyTransferModeEnumType).
	EnergyTransfer []string `json:"energyTransfer,omitempty"`
}

// putBody is the body of PUT /tokens/{id}.
type putBody struct {
	Status  string `json:"status"`
	GroupID string `json:"groupId"`

	Balance        json.Number     `json:"balance"`
	Tariff         json.RawMessage `json:"tariff"`
	EnergyTransfer []string        `json:"energyTransfer"`
}

// The messages of the errors the API writes itself.
const (
	msgStoreFailed = "token store failed"
	msgNotFound    = "token not found"
	msgNoRoute     = "no such route"
)

// separator separates the energy transfers of a token.Account.
const separator = ","

// handler serves the routes of the token API on one token.Store.
type handler struct {
	tokens token.Store
}

// NewHandler returns an http.Handler that serves the token API on tokens.
// It is safe for concurrent use when tokens is.
func NewHandler(tokens token.Store) http.Handler {
	routes := handler{tokens: tokens}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /tokens", routes.list)
	mux.HandleFunc("GET /tokens/{id}", routes.get)
	mux.HandleFunc("PUT /tokens/{id}", routes.put)
	mux.HandleFunc("DELETE /tokens/{id}", routes.remove)
	// The patterns with no method catch the methods a route does not
	// have, and "/" every other path, so those answers are JSON too.
	mux.Handle("/tokens", httpjson.NotAllowed("GET, HEAD"))
	mux.Handle("/tokens/{id}", httpjson.NotAllowed("DELETE, GET, HEAD, PUT"))
	mux.HandleFunc("/", func(writer http.ResponseWriter, _ *http.Request) {
		httpjson.Error(writer, http.StatusNotFound, msgNoRoute)
	})

	return mux
}

func (h handler) list(writer http.ResponseWriter, request *http.Request) {
	tokens, err := h.tokens.List(request.Context())
	if err != nil {
		httpjson.Error(writer, http.StatusInternalServerError, msgStoreFailed)

		return
	}

	body := []Token{}
	for _, tok := range tokens {
		body = append(body, fromToken(tok))
	}

	httpjson.Write(writer, http.StatusOK, body)
}

func (h handler) get(writer http.ResponseWriter, request *http.Request) {
	tokenID, ok := pathID(writer, request)
	if !ok {
		return
	}

	found, err := h.tokens.Get(request.Context(), tokenID)
	if !h.storeOK(writer, err) {
		return
	}

	httpjson.Write(writer, http.StatusOK, fromToken(found))
}

func (h handler) put(writer http.ResponseWriter, request *http.Request) {
	tokenID, idOK := pathID(writer, request)
	if !idOK {
		return
	}

	tok, bodyOK := readToken(writer, request, tokenID)
	if !bodyOK {
		return
	}

	err := h.tokens.Put(request.Context(), tok)
	if !h.storeOK(writer, err) {
		return
	}

	httpjson.Write(writer, http.StatusOK, fromToken(tok))
}

func (h handler) remove(writer http.ResponseWriter, request *http.Request) {
	tokenID, ok := pathID(writer, request)
	if !ok {
		return
	}

	err := h.tokens.Delete(request.Context(), tokenID)
	if !h.storeOK(writer, err) {
		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

// storeOK writes the answer to a failed store call and reports whether err
// is nil.
func (handler) storeOK(writer http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, token.ErrNotFound):
		httpjson.Error(writer, http.StatusNotFound, msgNotFound)
	default:
		httpjson.Error(writer, http.StatusInternalServerError, msgStoreFailed)
	}

	return false
}

// pathID reads the id of the path. On an invalid id it writes 400 and
// returns false.
func pathID(
	writer http.ResponseWriter,
	request *http.Request,
) (token.ID, bool) {
	tokenID, err := token.NewID(request.PathValue("id"))
	if err != nil {
		httpjson.Error(writer, http.StatusBadRequest, err.Error())

		return "", false
	}

	return tokenID, true
}

// readToken returns the token of a PUT. On a bad body it writes 400 or 413 and
// returns false.
func readToken(
	writer http.ResponseWriter,
	request *http.Request,
	tokenID token.ID,
) (token.Token, bool) {
	var (
		body putBody
		tok  token.Token
	)

	if !httpjson.Read(writer, request, &body) {
		return tok, false
	}

	var statusErr, groupErr error

	tok.ID = tokenID
	tok.Status, statusErr = token.NewStatus(body.Status)

	if body.GroupID != "" {
		tok.GroupID, groupErr = token.NewID(body.GroupID)
	}

	account, accountErr := readAccount(body)
	tok.Account = account

	err := errors.Join(statusErr, groupErr, accountErr)
	if err != nil {
		httpjson.Error(writer, http.StatusBadRequest, err.Error())

		return tok, false
	}

	return tok, true
}

// readAccount returns the account in the body of a PUT.
func readAccount(body putBody) (token.Account, error) {
	account := token.Account{
		Balance:        body.Balance.String(),
		Tariff:         "",
		EnergyTransfer: strings.Join(body.EnergyTransfer, separator),
	}

	if tariff := string(body.Tariff); tariff != "null" {
		account.Tariff = tariff
	}

	_, err := accounts.Read(account)

	return account, errors.Join(token.CheckBalance(account.Balance), err)
}

func fromToken(tok token.Token) Token {
	shown := Token{
		ID:             tok.ID.String(),
		Status:         tok.Status.String(),
		GroupID:        tok.GroupID.String(),
		Balance:        json.Number(tok.Account.Balance),
		Tariff:         json.RawMessage(tok.Account.Tariff),
		EnergyTransfer: nil,
	}

	if tok.Account.EnergyTransfer != "" {
		shown.EnergyTransfer = strings.Split(
			tok.Account.EnergyTransfer, separator,
		)
	}

	return shown
}
