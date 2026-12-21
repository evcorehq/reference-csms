package commandapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The Command API's messages take the spec's field names as their JSON
// names, so a spec payload is almost a protojson document. Two things
// differ, and this file converts them:
//
//   - Enumerations. The spec writes "Hard" or "Energy.Active.Import.Register";
//     the proto enum value is RESET_TYPE_HARD or
//     MEASURAND_ENERGY_ACTIVE_IMPORT_REGISTER.
//   - Decimals. The spec writes a decimal as a JSON number; the Command API
//     keeps it as a string, so no digit is lost.

// errTrailingData reports a body with more than one JSON value.
var errTrailingData = errors.New("body: data after the JSON object")

// errNotObject reports a body that is no JSON object.
var errNotObject = errors.New("body: not a JSON object")

// errStationInBody reports a body that names the station: the station id
// is in the path.
var errStationInBody = errors.New(
	"body: member stationId: the station id is in the path",
)

// bodyError is the format of an error in the body.
const bodyError = "body: %w"

// The positions this file reads by index.
const (
	// zeroValue is the index of the proto zero value of an enum, which is
	// no spec value.
	zeroValue = 0
	// firstSpecValue is the index of the first spec value of an enum.
	firstSpecValue = 1
	// firstLetter is the length of the first letter of a word of an enum
	// value name, which is ASCII.
	firstLetter = 1
)

// dropRune tells strings.Map to drop a character.
const dropRune = -1

// stringValue returns text as a protoreflect value.
func stringValue(text string) protoreflect.Value {
	return protoreflect.ValueOfString(text)
}

// readReq decodes body, a .req payload as the spec writes it, into message.
func readReq(body []byte, message proto.Message) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()

	var payload any

	err := decoder.Decode(&payload)
	if err != nil {
		return fmt.Errorf(bodyError, err)
	}

	if decoder.More() {
		return errTrailingData
	}

	object, isObject := payload.(map[string]any)
	if !isObject {
		return errNotObject
	}

	descriptor := message.ProtoReflect().Descriptor()

	converted, err := json.Marshal(toProto(descriptor, object))
	if err != nil {
		return fmt.Errorf(bodyError, err)
	}

	err = unmarshal.Unmarshal(converted, message)
	if err != nil {
		return fmt.Errorf(bodyError, err)
	}

	// protojson takes stationId and station_id alike. The path gives the
	// station, so a body that sets it is refused.
	if message.ProtoReflect().Has(descriptor.Fields().ByName(stationIDField)) {
		return errStationInBody
	}

	return nil
}

// writeConf encodes message, a .conf, as the spec writes its payload.
func writeConf(message proto.Message) ([]byte, error) {
	encoded, err := marshal.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w",
			message.ProtoReflect().Descriptor().Name(), err)
	}

	var object map[string]any

	err = json.Unmarshal(encoded, &object)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w",
			message.ProtoReflect().Descriptor().Name(), err)
	}

	converted, err := json.Marshal(
		fromProto(message.ProtoReflect().Descriptor(), object),
	)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w",
			message.ProtoReflect().Descriptor().Name(), err)
	}

	return converted, nil
}

// toProto returns object, a spec payload of the message descriptor, with
// each enumeration and decimal in protojson form. Members it does not know
// stay, so protojson refuses them.
func toProto(
	descriptor protoreflect.MessageDescriptor,
	object map[string]any,
) map[string]any {
	converted := make(map[string]any, len(object))

	for name, value := range object {
		field := descriptor.Fields().ByJSONName(name)
		if field == nil {
			converted[name] = value

			continue
		}

		converted[name] = each(value, func(item any) any {
			return fieldToProto(field, item)
		})
	}

	return converted
}

// fieldToProto converts one value of field from the spec's form.
func fieldToProto(field protoreflect.FieldDescriptor, value any) any {
	switch typed := value.(type) {
	case string:
		if field.Kind() == protoreflect.EnumKind {
			return enumName(field.Enum(), typed)
		}
	case json.Number:
		if field.Kind() == protoreflect.StringKind {
			return typed.String()
		}
	case map[string]any:
		if field.Kind() == protoreflect.MessageKind {
			return toProto(field.Message(), typed)
		}
	default:
	}

	return value
}

// fromProto returns object, the protojson form of a message of descriptor,
// with each enumeration in the spec's form.
func fromProto(
	descriptor protoreflect.MessageDescriptor,
	object map[string]any,
) map[string]any {
	for name, value := range object {
		field := descriptor.Fields().ByJSONName(name)
		if field == nil {
			continue
		}

		object[name] = each(value, func(item any) any {
			return fieldFromProto(field, item)
		})
	}

	return object
}

// fieldFromProto converts one value of field to the spec's form.
func fieldFromProto(field protoreflect.FieldDescriptor, value any) any {
	switch typed := value.(type) {
	case string:
		if field.Kind() == protoreflect.EnumKind {
			return specEnum(field.Enum(), typed)
		}
	case map[string]any:
		if field.Kind() == protoreflect.MessageKind {
			return fromProto(field.Message(), typed)
		}
	default:
	}

	return value
}

// each applies convert to value, or to each item when value is a list.
func each(value any, convert func(any) any) any {
	list, isList := value.([]any)
	if !isList {
		return convert(value)
	}

	converted := make([]any, len(list))
	for index, item := range list {
		converted[index] = convert(item)
	}

	return converted
}

// enumName returns the proto name of the value of enum that the spec
// writes as text, or text itself when enum has no such value, so protojson
// refuses it. The match ignores case and every character that is not a
// letter or a digit: "Energy.Active.Import.Register" is
// MEASURAND_ENERGY_ACTIVE_IMPORT_REGISTER. The first value, the proto
// zero value, is no spec value and never matches.
func enumName(enum protoreflect.EnumDescriptor, text string) string {
	prefix := enumPrefix(enum)
	want := squash(text)

	for index := firstSpecValue; index < enum.Values().Len(); index++ {
		name := string(enum.Values().Get(index).Name())
		if squash(strings.TrimPrefix(name, prefix)) == want {
			return name
		}
	}

	return text
}

// specEnum returns the spec's form of the proto enum value name: each word
// of the name after the prefix, with its first letter in upper case and
// the rest in lower case. RESET_STATUS_REJECTED is Rejected and
// UNLOCK_STATUS_UNLOCK_FAILED is UnlockFailed, as in the Core
// confirmations.
func specEnum(enum protoreflect.EnumDescriptor, name string) string {
	words := strings.Split(strings.TrimPrefix(name, enumPrefix(enum)), "_")

	var text strings.Builder

	for _, word := range words {
		if word == "" {
			continue
		}

		text.WriteString(word[:firstLetter])
		text.WriteString(strings.ToLower(word[firstLetter:]))
	}

	return text.String()
}

// enumPrefix returns the prefix of every value name of enum: the name of
// its zero value without UNSPECIFIED, as buf lint requires.
func enumPrefix(enum protoreflect.EnumDescriptor) string {
	zero := string(enum.Values().Get(zeroValue).Name())

	return strings.TrimSuffix(zero, "UNSPECIFIED")
}

// squash returns text in upper case with only its letters and digits.
func squash(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			return unicode.ToUpper(char)
		}

		return dropRune
	}, text)
}
