package tui

import (
	"strings"
	"unicode"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// specName returns the name that the OCPP 1.6 spec gives an enumeration
// value of ocppapi: "SuspendedEV" for CHARGE_POINT_STATUS_SUSPENDED_EV. It
// is empty for UNSPECIFIED, which is no spec value.
//
// Most names are the words of the proto name, each with an upper case first
// letter. specWord and unitName hold the others.
func specName(value protoreflect.Enum) string {
	if value.Number() == 0 {
		return ""
	}

	descriptor := value.Descriptor()
	enum := string(descriptor.Name())
	values := descriptor.Values()

	name := values.ByNumber(value.Number())
	if name == nil {
		return "?"
	}

	short := strings.TrimPrefix(
		string(name.Name()), upperSnake(enum)+"_",
	)

	separator := ""

	switch enum {
	case "Measurand", "ReadingContext":
		separator = "."
	case "Phase":
		return strings.ReplaceAll(short, "_", "-")
	case "UnitOfMeasure":
		return unitName(short)
	default:
	}

	words := strings.Split(short, "_")
	for index, word := range words {
		words[index] = specWord(word)
	}

	return strings.Join(words, separator)
}

// specWord returns one upper case word of a proto name as the spec writes
// it.
func specWord(word string) string {
	switch word {
	case "EV", "EVSE", "RPM", "CSL":
		return word
	case "SOC":
		return "SoC"
	default:
		return word[:1] + strings.ToLower(word[1:])
	}
}

// unitName returns a UnitOfMeasure as the spec writes it (OCPP 1.6, section
// 7.45). The percent sign stands for Percent.
func unitName(short string) string {
	switch short {
	case "WH":
		return "Wh"
	case "KWH":
		return "kWh"
	case "KW":
		return "kW"
	case "KVA":
		return "kVA"
	case "VAR", "KVAR", "VARH", "KVARH":
		return strings.ToLower(short)
	case "CELSIUS", "FAHRENHEIT":
		return specWord(short)
	case "PERCENT":
		return "%"
	default:
		return short
	}
}

// upperSnake returns the prefix that the values of an enumeration have:
// "CHARGE_POINT_STATUS" for "ChargePointStatus".
func upperSnake(name string) string {
	out := make([]rune, 0, len(name)+len(name))

	for index, letter := range name {
		if index > 0 && unicode.IsUpper(letter) {
			out = append(out, '_')
		}

		out = append(out, unicode.ToUpper(letter))
	}

	return string(out)
}
