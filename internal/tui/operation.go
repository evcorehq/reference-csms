package tui

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/evcorehq/ocppapi/ocpp16/command"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Errors of a field of a command.
var (
	errNotInteger = errors.New("not an integer of 32 bits")
	errNotObject  = errors.New("not a JSON object")
	errNotArray   = errors.New("not a JSON array")
	errNotTime    = errors.New("not a dateTime such as 2027-01-31T08:00:00Z")
)

// operations returns the operations that the Central System starts, by
// name. They come from the Command API itself, so a new operation shows up
// with the next version of ocppapi.
func operations() []protoreflect.MethodDescriptor {
	methods := command.File_ocppapi_ocpp16_command_v1_command_proto.
		Services().Get(0).Methods()
	found := make([]protoreflect.MethodDescriptor, methods.Len())

	for index := range found {
		found[index] = methods.Get(index)
	}

	slices.SortFunc(found, func(a, b protoreflect.MethodDescriptor) int {
		return strings.Compare(string(a.Name()), string(b.Name()))
	})

	return found
}

// parameter is a field of a .req payload, with the text that the user
// entered.
type parameter struct {
	field protoreflect.FieldDescriptor
	text  string
}

// parameters returns the fields of the request of an operation. The station
// is not one of them, because it is no field of the spec.
func parameters(operation protoreflect.MethodDescriptor) []*parameter {
	fields := operation.Input().Fields()
	found := make([]*parameter, 0, fields.Len())

	for index := range fields.Len() {
		field := fields.Get(index)
		if field.Name() != "station_id" {
			found = append(found, &parameter{field: field, text: ""})
		}
	}

	return found
}

// name returns the name of the field in the spec.
func (p *parameter) name() string {
	return p.field.JSONName()
}

// isOptional tells that the payload may leave the field out.
func (p *parameter) isOptional() bool {
	return (p.field.HasPresence() || p.field.IsList() ||
		isOptionalEnum(p.name())) && !isRequired(p.name())
}

// isOptionalEnum names the enumerations that a payload may leave out (OCPP
// 1.6, sections 6.13 and 6.21). Their zero value in the proto stands for a
// field that is not there, so the Command API does not tell.
func isOptionalEnum(name string) bool {
	return name == "chargingProfilePurpose" || name == "chargingRateUnit"
}

// isRequired names the fields that hold a dateTime or an object and are
// required (OCPP 1.6, sections 6.37, 6.43 and 6.55, and the Security
// Whitepaper, sections 5.3, 5.9 and 5.21). A message in a proto can always be
// absent, so the Command API does not tell.
func isRequired(name string) bool {
	switch name {
	case "expiryDate", "retrieveDate",
		"certificateHashData", "csChargingProfiles", "log", "firmware":
		return true
	default:
		return false
	}
}

// isTime tells that the field is a dateTime.
func (p *parameter) isTime() bool {
	return p.field.Kind() == protoreflect.MessageKind &&
		p.field.Message().FullName() == "google.protobuf.Timestamp"
}

// isArray tells that the field is a list of objects.
func (p *parameter) isArray() bool {
	return p.field.Kind() == protoreflect.MessageKind && p.field.IsList()
}

// hint returns what the field takes.
func (p *parameter) hint() string {
	var hint string

	//nolint:exhaustive // the Command API has only these kinds
	switch p.field.Kind() {
	case protoreflect.Int32Kind:
		hint = "integer"
	case protoreflect.MessageKind:
		hint = "JSON object"
	case protoreflect.EnumKind:
		hint = "one of"
	default:
		hint = "text"
	}

	switch {
	case p.isTime():
		hint = "dateTime"
	case p.isArray():
		hint = "JSON array"
	case p.field.IsList():
		hint = "a comma between items"
	default:
	}

	if p.isOptional() {
		hint += ", optional"
	}

	return hint
}

// options returns the spec names of the values of an enumeration, or
// nothing for a field of another kind. An optional enumeration starts with
// the empty name, which leaves the field out.
func (p *parameter) options() []string {
	if p.field.Kind() != protoreflect.EnumKind {
		return nil
	}

	values := p.field.Enum().Values()
	names := make([]string, 0, values.Len())

	if p.isOptional() {
		names = append(names, "")
	}

	for index := 1; index < values.Len(); index++ {
		names = append(names, specValueName(values.Get(index)))
	}

	return names
}

// check tells why text cannot be a value of the field. The API checks the
// rules of the spec.
func (p *parameter) check(text string) error {
	if text == "" && p.isOptional() {
		return nil
	}

	switch {
	case p.field.Kind() == protoreflect.Int32Kind:
		return checkInteger(text)
	case p.isTime():
		return checkTime(text)
	case p.isArray():
		return checkArray(text)
	case p.field.Kind() == protoreflect.MessageKind:
		return checkObject(text)
	default:
		return nil
	}
}

func checkInteger(text string) error {
	_, err := strconv.ParseInt(text, 10, 32)
	if err != nil {
		return errNotInteger
	}

	return nil
}

func checkObject(text string) error {
	var object map[string]any

	err := json.Unmarshal([]byte(text), &object)
	if err != nil || object == nil {
		return errNotObject
	}

	return nil
}

func checkArray(text string) error {
	var array []map[string]any

	err := json.Unmarshal([]byte(text), &array)
	if err != nil || array == nil {
		return errNotArray
	}

	return nil
}

func checkTime(text string) error {
	_, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return errNotTime
	}

	return nil
}

// json returns the value as JSON. A number that the user did not enter yet
// is null.
func (p *parameter) json() string {
	switch {
	case p.text == "" && p.field.Kind() == protoreflect.Int32Kind:
		return "null"
	case p.isTime():
		return quoted(p.text)
	case p.field.Kind() == protoreflect.Int32Kind,
		p.field.Kind() == protoreflect.MessageKind:
		return p.text
	case p.field.IsList():
		items := strings.Split(p.text, ",")
		for index, item := range items {
			items[index] = quoted(strings.TrimSpace(item))
		}

		return "[" + strings.Join(items, ",") + "]"
	default:
		return quoted(p.text)
	}
}

// quoted returns text as a JSON string.
func quoted(text string) string {
	var line bytes.Buffer

	encoder := json.NewEncoder(&line)
	encoder.SetEscapeHTML(false)

	//nolint:errchkjson // a string always encodes, a buffer always writes
	_ = encoder.Encode(text)

	return strings.TrimSpace(line.String())
}

// indented returns a JSON text with one member in each line, or the text
// itself when it is no JSON.
func indented(text string) string {
	var lines bytes.Buffer

	err := json.Indent(&lines, []byte(text), "", "  ")
	if err != nil {
		return text
	}

	return lines.String()
}

// payload returns the .req payload as the spec writes it. It leaves out the
// optional fields without a value.
func payload(all []*parameter) string {
	members := make([]string, 0, len(all))

	for _, each := range all {
		if each.text != "" || !each.isOptional() {
			members = append(members, quoted(each.name())+":"+each.json())
		}
	}

	return "{" + strings.Join(members, ",") + "}"
}
