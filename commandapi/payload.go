package commandapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The Command API's messages take the spec's field names as their JSON
// names, so a spec payload is almost a protojson document. Two things
// differ, and this file converts them:
//
//   - Enumerations. The spec writes "Hard" or "UnlockFailed"; the proto enum
//     value is RESET_TYPE_HARD or UNLOCK_STATUS_UNLOCK_FAILED. The spec's
//     form is the words of the proto name after its prefix, each with an
//     upper case first letter. Only the hash algorithms, such as SHA256,
//     stay in upper case. That holds for every enumeration of the operations
//     of this API; a dotted value such as Energy.Active.Import.Register
//     would need a table.
//   - Decimals. The spec writes a decimal as a JSON number; the Command API
//     keeps it as a string, so no digit is lost.

// errUnsetEnum reports a .conf with an enumeration field at its proto zero
// value, which is no spec value.
var errUnsetEnum = errors.New("enumeration field not set")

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

// hashFamily starts the names of the hash algorithms: SHA256, SHA384 and
// SHA512.
const hashFamily = "SHA"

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
	err := checkEnums(message.ProtoReflect())
	if err != nil {
		return nil, err
	}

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
// with each enumeration and decimal in the spec's form.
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

		if isDecimal(field) {
			return json.Number(typed)
		}
	case map[string]any:
		if field.Kind() == protoreflect.MessageKind {
			return fromProto(field.Message(), typed)
		}
	default:
	}

	return value
}

// isDecimal tells that field holds a decimal of the spec, which the proto
// carries as text: limit and minChargingRate (OCPP 1.6, sections 7.13 and
// 7.14).
func isDecimal(field protoreflect.FieldDescriptor) bool {
	return field.Name() == "limit" || field.Name() == "min_charging_rate"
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
// refuses it. The match is exact, as the spec's enumerations are: "Soft"
// is RESET_TYPE_SOFT, and "soft" matches nothing. The first value, the
// proto zero value, is no spec value and never matches.
func enumName(enum protoreflect.EnumDescriptor, text string) string {
	for index := firstSpecValue; index < enum.Values().Len(); index++ {
		name := string(enum.Values().Get(index).Name())
		if specEnum(enum, name) == text {
			return name
		}
	}

	return text
}

// specEnum returns the spec's form of the proto enum value name: each word
// of the name after the prefix, with its first letter in upper case and
// the rest in lower case. RESET_STATUS_REJECTED is Rejected and
// UNLOCK_STATUS_UNLOCK_FAILED is UnlockFailed, as in the confirmations.
func specEnum(enum protoreflect.EnumDescriptor, name string) string {
	words := strings.Split(strings.TrimPrefix(name, enumPrefix(enum)), "_")

	var text strings.Builder

	for _, word := range words {
		if word == "" {
			continue
		}

		if strings.HasPrefix(word, hashFamily) {
			text.WriteString(word)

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

// checkEnums returns errUnsetEnum, with the field's name, when an
// enumeration field of message, or of a message inside it, holds the proto
// zero value: written out it would be "Unspecified", which no spec
// enumeration has. An optional field that is not set is left out and
// passes.
func checkEnums(message protoreflect.Message) error {
	fields := message.Descriptor().Fields()

	for index := range fields.Len() {
		field := fields.Get(index)
		if field.HasPresence() && !message.Has(field) {
			continue
		}

		err := checkField(message, field)
		if err != nil {
			return err
		}
	}

	return nil
}

// checkField runs checkEnums on one field of message: each item of a list,
// the message of a message field, the value of an enumeration field.
func checkField(
	message protoreflect.Message,
	field protoreflect.FieldDescriptor,
) error {
	value := message.Get(field)

	if field.IsList() {
		list := value.List()
		for item := range list.Len() {
			err := checkValue(field, list.Get(item))
			if err != nil {
				return err
			}
		}

		return nil
	}

	return checkValue(field, value)
}

// checkValue checks one value of field.
func checkValue(
	field protoreflect.FieldDescriptor,
	value protoreflect.Value,
) error {
	//nolint:exhaustive // only enumerations and messages hold enumerations
	switch field.Kind() {
	case protoreflect.EnumKind:
		if value.Enum() == zeroValue {
			return fmt.Errorf("%w: %s", errUnsetEnum, field.FullName())
		}
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return checkEnums(value.Message())
	default:
	}

	return nil
}
