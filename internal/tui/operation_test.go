//go:build !functional && !integration

package tui

import (
	"encoding/json"
	"errors"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// The operations that more than one test uses.
const (
	remoteStart      = "RemoteStartTransaction"
	getConfiguration = "GetConfiguration"
	reserveNow       = "ReserveNow"
	sendLocalList    = "SendLocalList"
	integer          = "integer"
)

// operationOf returns the operation with the given name.
//
//nolint:ireturn // the descriptor has no other type
func operationOf(t *testing.T, name string) protoreflect.MethodDescriptor {
	t.Helper()

	for _, operation := range operations() {
		if string(operation.Name()) == name {
			return operation
		}
	}

	t.Fatalf("no operation %s", name)

	return nil
}

func TestPayload(t *testing.T) {
	t.Parallel()

	const profile = `{"stackLevel":0}`

	tests := []struct {
		operation string
		texts     []string
		want      string
	}{
		{"ClearCache", nil, `{}`},
		{"Reset", []string{"Soft"}, `{"type":"Soft"}`},
		{
			remoteStart,
			[]string{"", "CARD-1", ""},
			`{"idTag":"CARD-1"}`,
		},
		{
			remoteStart,
			[]string{"1", `a"<b`, profile},
			`{"connectorId":1,"idTag":"a\"<b","chargingProfile":` +
				profile + `}`,
		},
		{getConfiguration, []string{""}, `{}`},
		{getConfiguration, []string{"A, B"}, `{"key":["A","B"]}`},
		{
			reserveNow,
			[]string{"1", "2027-01-31T08:00:00Z", "CARD-2"},
			`{"connectorId":1,"expiryDate":"2027-01-31T08:00:00Z",` +
				`"idTag":"CARD-2","reservationId":null}`,
		},
		{
			sendLocalList,
			[]string{"7", `[{"idTag":"CARD-2"}]`, "Full"},
			`{"listVersion":7,` +
				`"localAuthorizationList":[{"idTag":"CARD-2"}],` +
				`"updateType":"Full"}`,
		},
		{"UnlockConnector", nil, `{"connectorId":null}`},
		{
			"ChangeConfiguration",
			[]string{"Key", ""},
			`{"key":"Key","value":""}`,
		},
	}

	for _, test := range tests {
		all := parameters(operationOf(t, test.operation))
		for index, text := range test.texts {
			all[index].text = text
		}

		got := payload(all)
		if got != test.want || !json.Valid([]byte(got)) {
			t.Errorf(
				"%s: payload = %s, want %s", test.operation, got, test.want,
			)
		}
	}
}

// Hints that more than one field has.
const (
	optionalInteger = "integer, optional"
	oneOf           = "one of"
)

func TestHint(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		remoteStart: {
			optionalInteger, "text", "JSON object, optional",
		},
		"RemoteStopTransaction": {integer},
		"Reset":                 {oneOf},
		reserveNow: {
			integer, "dateTime", "text", "text, optional", integer,
		},
		sendLocalList: {integer, "JSON array, optional", oneOf},
		"GetLog": {
			oneOf, integer, optionalInteger, optionalInteger,
			"JSON object",
		},
		getConfiguration: {"a comma between items, optional"},
	}

	for name, want := range tests {
		for index, each := range parameters(operationOf(t, name)) {
			if got := each.hint(); got != want[index] {
				t.Errorf(
					"%s %s: hint = %q, want %q",
					name, each.name(), got, want[index],
				)
			}
		}
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()

	start := parameters(operationOf(t, remoteStart))
	stop := parameters(operationOf(t, "RemoteStopTransaction"))[0]

	expiry := parameters(operationOf(t, reserveNow))[1]
	list := parameters(operationOf(t, sendLocalList))[1]

	tests := []struct {
		parameter *parameter
		text      string
		want      error
	}{
		{start[0], "", nil},
		{start[0], "-1", nil},
		{start[0], "x", errNotInteger},
		{start[0], "1.5", errNotInteger},
		{start[0], "2147483648", errNotInteger},
		{start[1], "", nil},
		{start[1], "CARD-1", nil},
		{start[2], "", nil},
		{start[2], "{}", nil},
		{start[2], "null", errNotObject},
		{start[2], "{", errNotObject},
		{stop, "4182", nil},
		{stop, "", errNotInteger},
		{expiry, "2027-01-31T08:00:00+01:00", nil},
		{expiry, "2027-01-31", errNotTime},
		{expiry, "", errNotTime},
		{list, "", nil},
		{list, `[{"idTag":"CARD-2"}]`, nil},
		{list, "{}", errNotArray},
		{list, "null", errNotArray},
	}

	for _, test := range tests {
		got := test.parameter.check(test.text)
		if !errors.Is(got, test.want) {
			t.Errorf(
				"%s: check(%q) = %v, want %v",
				test.parameter.name(), test.text, got, test.want,
			)
		}
	}
}

// TestCommandSection checks that the window names the section of each
// operation.
func TestCommandSection(t *testing.T) {
	t.Parallel()

	for _, operation := range operations() {
		if commandSection(string(operation.Name())) == "" {
			t.Errorf("no section for %s", operation.Name())
		}
	}
}

func TestIndented(t *testing.T) {
	t.Parallel()

	if got := indented(`{"a":1}`); got != "{\n  \"a\": 1\n}" {
		t.Errorf("indented = %q", got)
	}

	if got := indented("no JSON"); got != "no JSON" {
		t.Errorf("indented without JSON = %q", got)
	}
}
