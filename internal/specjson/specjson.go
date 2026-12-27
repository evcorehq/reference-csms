// Package specjson converts between the JSON payload that the OCPP spec writes
// and the messages of the engine's APIs.
package specjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	types201 "github.com/evcorehq/ocppapi/ocpp201/types"
	types21 "github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The Command API's messages take the spec's field names as their JSON
// names, so a spec payload is almost a protojson document. Two things
// differ, and this package converts them:
//
//   - Enumerations. The spec writes "Hard" or "UnlockFailed"; the proto enum
//     value is RESET_TYPE_HARD or UNLOCK_STATUS_UNLOCK_FAILED. In OCPP 2.0.1
//     and 2.1 the option spec_value of the proto value holds the spec's form.
//     In OCPP 1.6 it is the words of the proto name after its prefix, each with
//     an upper case first letter. Only the hash algorithms, such as SHA256,
//     stay in upper case. That holds for every enumeration of the operations
//     of OCPP 1.6; a dotted value such as Energy.Active.Import.Register
//     would need a table.
//   - Decimals and customData. The spec writes a decimal as a JSON number and
//     customData as an object; the Command API keeps their JSON text in a
//     string, so nothing is lost. In OCPP 2.0.1 and 2.1 the option
//     encoding marks these fields.

// errUnsetEnum reports a .conf with an enumeration field at its proto zero
// value, which is no spec value.
var errUnsetEnum = errors.New("enumeration field not set")

// errTrailingData reports a body with more than one JSON value.
var errTrailingData = errors.New("body: data after the JSON object")

// errNotObject reports a body that is no JSON object.
var errNotObject = errors.New("body: not a JSON object")

// bodyError is the format of an error in the body.
const bodyError = "body: %w"

// unmarshal and marshal are the protojson options: unknown
// members are refused, and members take the JSON names, which are the
// spec's names. A field the spec requires has no presence in the Command
// API, so EmitDefaultValues writes it even at its zero value (readonly
// false in a KeyValue); an optional field that is not set is left out.
//
//nolint:gochecknoglobals,exhaustruct_v5 // read-only option values
var (
	unmarshal = protojson.UnmarshalOptions{
		AllowPartial:   false,
		DiscardUnknown: false,
		RecursionLimit: 0,
		Resolver:       nil,
	}
	marshal = protojson.MarshalOptions{
		Multiline:         false,
		Indent:            "",
		AllowPartial:      false,
		UseProtoNames:     false,
		UseEnumNumbers:    false,
		EmitUnpopulated:   false,
		EmitDefaultValues: true,
		Resolver:          nil,
	}
)

// The positions this file reads by index.
const (
	// zeroValue is the index of the proto zero value of an enum, which is
	// no spec value.
	zeroValue = 0
	// noItems is the length of an empty list.
	noItems = 0
	// firstSpecValue is the index of the first spec value of an enum.
	firstSpecValue = 1
	// firstLetter is the length of the first letter of a word of an enum
	// value name, which is ASCII.
	firstLetter = 1
)

// hashFamily starts the names of the hash algorithms: SHA256, SHA384 and
// SHA512.
const hashFamily = "SHA"

// Read decodes body, a payload or a data type as the spec writes it, into
// message. An unknown member is an error.
func Read(body []byte, message proto.Message) error {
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

	return nil
}

// Convert writes from, a message or data type of one OCPP version, into target,
// the same one of another version. A field or an enumeration value that target
// does not have is an error. OCPP 2.1 has each one of OCPP 2.0.1.
func Convert(from, target proto.Message) error {
	payload, err := Write(from)
	if err != nil {
		return err
	}

	return Read(payload, target)
}

// Write encodes message as the spec writes its payload.
func Write(message proto.Message) ([]byte, error) {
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

		if holdsJSON(field) {
			converted[name] = jsonText(value)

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
		if isText(field.Kind()) {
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

// isText reports whether the Command API holds a JSON number of a field of kind
// as text. protojson takes the number of an enumeration value, and the spec
// does not: as text, no value matches it.
func isText(kind protoreflect.Kind) bool {
	return kind == protoreflect.StringKind || kind == protoreflect.EnumKind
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

		if omitsUnset(field) && isUnset(field, value) {
			delete(object, name)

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
		return textFromProto(field, typed)
	case map[string]any:
		if field.Kind() == protoreflect.MessageKind {
			return fromProto(field.Message(), typed)
		}
	default:
	}

	return value
}

// textFromProto converts text, a string of protojson, to the spec's form.
func textFromProto(field protoreflect.FieldDescriptor, text string) any {
	switch {
	case field.Kind() == protoreflect.EnumKind:
		return specEnum(field.Enum(), text)
	case isDecimal(field) || holdsJSON(field):
		return json.RawMessage(text)
	default:
		return text
	}
}

// jsonText returns value, a JSON value of the payload, as text.
func jsonText(value any) any {
	text, err := json.Marshal(value)
	if err != nil {
		return value
	}

	return string(text)
}

// hasEncoding tells that field, a string field of OCPP 2.0.1 or 2.1, holds a
// value that is no string in the spec: one with the given encoding of its
// version.
func hasEncoding(
	field protoreflect.FieldDescriptor,
	in201 types201.Encoding,
	in21 types21.Encoding,
) bool {
	options := field.Options()

	return proto.GetExtension(options, types201.E_Encoding) == in201 ||
		proto.GetExtension(options, types21.E_Encoding) == in21
}

// holdsJSON tells that field holds any JSON value, as text: customData.
func holdsJSON(field protoreflect.FieldDescriptor) bool {
	return hasEncoding(
		field, types201.Encoding_ENCODING_JSON, types21.Encoding_ENCODING_JSON,
	)
}

// omitsUnset tells that an empty list or the proto zero value of an enumeration
// means that the payload has no such member. It holds for OCPP 2.0.1 and 2.1:
// the spec allows no empty list, and an optional enumeration is not marked in
// the proto.
func omitsUnset(field protoreflect.FieldDescriptor) bool {
	return strings.HasPrefix(
		string(field.ParentFile().Package()), "ocppapi.ocpp2",
	)
}

// isUnset tells that value, in protojson form, is an empty list or the proto
// zero value of an enumeration.
func isUnset(field protoreflect.FieldDescriptor, value any) bool {
	switch typed := value.(type) {
	case []any:
		return len(typed) == noItems
	case string:
		return field.Kind() == protoreflect.EnumKind &&
			typed == string(field.Enum().Values().Get(zeroValue).Name())
	default:
		return false
	}
}

// isDecimal tells that field holds a decimal of the spec, which the proto
// carries as text. In OCPP 1.6 these are limit and minChargingRate (sections
// 7.13 and 7.14).
func isDecimal(field protoreflect.FieldDescriptor) bool {
	return hasEncoding(
		field,
		types201.Encoding_ENCODING_DECIMAL, types21.Encoding_ENCODING_DECIMAL,
	) || field.Name() == "limit" || field.Name() == "min_charging_rate"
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

// specValue returns the option spec_value of the enum value name, or "" when it
// has none.
func specValue(enum protoreflect.EnumDescriptor, name string) string {
	value := enum.Values().ByName(protoreflect.Name(name))
	if value == nil {
		return ""
	}

	options := value.Options()
	if proto.HasExtension(options, types21.E_SpecValue) {
		return fmt.Sprint(proto.GetExtension(options, types21.E_SpecValue))
	}

	return fmt.Sprint(proto.GetExtension(options, types201.E_SpecValue))
}

// specEnum returns the spec's form of the proto enum value name: each word
// of the name after the prefix, with its first letter in upper case and
// the rest in lower case. RESET_STATUS_REJECTED is Rejected and
// UNLOCK_STATUS_UNLOCK_FAILED is UnlockFailed, as in the confirmations. A value
// with the option spec_value has that form.
func specEnum(enum protoreflect.EnumDescriptor, name string) string {
	spec := specValue(enum, name)
	if spec != "" {
		return spec
	}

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
		if value.Enum() == zeroValue && !omitsUnset(field) {
			return fmt.Errorf("%w: %s", errUnsetEnum, field.FullName())
		}
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return checkEnums(value.Message())
	default:
	}

	return nil
}
