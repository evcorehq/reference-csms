package tui

import (
	"strconv"
	"strings"

	"github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// field is one line of a decoded message.
type field struct {
	// depth counts the messages around the field.
	depth int
	name  string
	value string
	// missing tells that the Charge Point did not send this optional field.
	missing bool
}

// messageFields returns the fields of message in the order of the spec,
// with the names of the spec. A field that holds a message is a line
// without a value, and its own fields stand below it.
func messageFields(message protoreflect.Message, depth int) []field {
	descriptors := message.Descriptor().Fields()
	found := make([]field, 0, descriptors.Len())

	for index := range descriptors.Len() {
		found = append(
			found, fieldLines(message, descriptors.Get(index), depth)...,
		)
	}

	return found
}

// fieldLines returns the lines of one field.
func fieldLines(
	message protoreflect.Message,
	descriptor protoreflect.FieldDescriptor,
	depth int,
) []field {
	name := descriptor.JSONName()
	value := message.Get(descriptor)

	isEnum := descriptor.Kind() == protoreflect.EnumKind

	switch {
	case descriptor.IsList():
		return listLines(name, value.List(), depth)
	case !message.Has(descriptor) && (descriptor.HasPresence() || isEnum):
		return []field{{
			depth: depth, name: name, value: "not sent", missing: true,
		}}
	case descriptor.Kind() == protoreflect.MessageKind:
		return nested(name, value.Message(), depth)
	case isEnum:
		text := enumName(descriptor.Enum(), value.Enum())

		return []field{{depth: depth, name: name, value: text, missing: false}}
	default:
		text := clean(value.String())

		return []field{{depth: depth, name: name, value: text, missing: false}}
	}
}

// listLines returns the lines of each message in a list.
func listLines(name string, list protoreflect.List, depth int) []field {
	found := make([]field, 0, list.Len())
	for index := range list.Len() {
		found = append(
			found, nested(name, list.Get(index).Message(), depth)...,
		)
	}

	return found
}

// nested returns the lines of a field that holds a message. A dateTime and
// a SampledValue take one line.
func nested(name string, message protoreflect.Message, depth int) []field {
	var text string

	switch typed := message.Interface().(type) {
	case *timestamppb.Timestamp:
		text = typed.AsTime().Format("2006-01-02T15:04:05Z07:00")
	case *types.SampledValue:
		text = sampledDetail(typed)
	default:
		return append(
			[]field{{depth: depth, name: name, value: "", missing: false}},
			messageFields(message, depth+1)...,
		)
	}

	return []field{{depth: depth, name: name, value: text, missing: false}}
}

// sampledDetail returns a SampledValue in one line: the value and each of
// its other fields that the Charge Point sent.
func sampledDetail(sampled *types.SampledValue) string {
	return strings.Join(present(
		clean(sampled.GetValue()),
		specName(sampled.GetUnit()),
		specName(sampled.GetMeasurand()),
		specName(sampled.GetPhase()),
		specName(sampled.GetLocation()),
		specName(sampled.GetContext()),
		specName(sampled.GetFormat()),
	), " ")
}

// enumName returns the spec name of an enumeration value.
func enumName(
	descriptor protoreflect.EnumDescriptor,
	number protoreflect.EnumNumber,
) string {
	name := descriptor.Values().ByNumber(number)
	if name == nil {
		return strconv.Itoa(int(number))
	}

	return specValueName(name)
}
