package commandapi

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// itemsPerMessage is the Variable that holds the most items that one request
// may have. Its instance is the name of the operation.
const itemsPerMessage = "ItemsPerMessage"

// getVariables is the operation whose answer reports the limits.
const getVariables = "GetVariables"

// noItems is the length of an empty list.
const noItems = 0

// limitedList is the list of a request that ItemsPerMessage limits.
type limitedList struct {
	// component is the Component that has the Variable.
	component string
	// field is the proto field of the list.
	field protoreflect.Name
}

// limitedLists holds the operations of OCPP 2.0.1 and 2.1 whose list the CSMS
// may cut, because each item has a result of its own (B05.FR.11, B06.FR.05,
// N04.FR.09 and N06.FR.04).
//
//nolint:gochecknoglobals // a read-only table
var limitedLists = map[string]limitedList{
	"SetVariables": {
		component: "DeviceDataCtrlr", field: "set_variable_data",
	},
	getVariables: {
		component: "DeviceDataCtrlr", field: "get_variable_data",
	},
	"SetVariableMonitoring": {
		component: "MonitoringCtrlr", field: "set_monitoring_data",
	},
	"ClearVariableMonitoring": {
		component: "MonitoringCtrlr", field: "id",
	},
}

// limitKey names one limit of one station. The identity is in lower case,
// because it is case insensitive (Part 4, section 3.1.1).
type limitKey struct {
	stationID string
	action    string
}

// limits holds the values of ItemsPerMessage that the stations reported. The
// zero value holds none. It is safe for concurrent use.
type limits struct {
	values sync.Map
}

// variableResults is the payload of GetVariablesResponse, as the spec writes
// it: the same in OCPP 2.0.1 and 2.1.
type variableResults struct {
	Results []variableResult `json:"getVariableResult"`
}

// variableResult is what the handler reads of a GetVariableResultType.
type variableResult struct {
	Component named  `json:"component"`
	Variable  named  `json:"variable"`
	Status    string `json:"attributeStatus"`
	Value     string `json:"attributeValue"`
}

// named is what the handler reads of a ComponentType and a VariableType.
type named struct {
	Name     string `json:"name"`
	Instance string `json:"instance"`
}

// learn keeps the limits in answer, the payload that the station answered to
// the operation action. It ignores the answer to any other operation than
// GetVariables.
func (l *limits) learn(stationID, action string, answer []byte) {
	if action != getVariables {
		return
	}

	var response variableResults

	// The handler wrote answer, so this cannot fail.
	_ = json.Unmarshal(answer, &response)

	for _, result := range response.Results {
		limited, limit := limitOf(result)
		if limit > noItems {
			l.values.Store(limitKey{
				stationID: strings.ToLower(stationID), action: limited,
			}, limit)
		}
	}
}

// limitOf returns the operation and the limit that result reports, or 0 when
// it reports none.
func limitOf(result variableResult) (string, int) {
	if result.Status != "Accepted" ||
		!strings.EqualFold(result.Variable.Name, itemsPerMessage) {
		return "", noItems
	}

	limit, err := strconv.Atoi(result.Value)
	if err != nil {
		return "", noItems
	}

	return limitedAction(result), limit
}

// limitedAction returns the operation that the Variable of result limits, or ""
// when it limits none that the handler splits.
func limitedAction(result variableResult) string {
	for action, list := range limitedLists {
		if strings.EqualFold(action, result.Variable.Instance) &&
			strings.EqualFold(list.component, result.Component.Name) {
			return action
		}
	}

	return ""
}

// split returns the requests to send for request, of the operation action: the
// request itself, or several that each hold no more items than the station
// allows.
func (l *limits) split(
	stationID, action string,
	request *dynamicpb.Message,
) []proto.Message {
	limit, isKnown := l.values.Load(limitKey{
		stationID: strings.ToLower(stationID), action: action,
	})

	most, isNumber := limit.(int)
	if !isKnown || !isNumber {
		return []proto.Message{request}
	}

	field := request.Descriptor().Fields().ByName(limitedLists[action].field)
	list := request.Get(field).List()

	if list.Len() <= most {
		return []proto.Message{request}
	}

	items := make([]protoreflect.Value, list.Len())
	for index := range items {
		items[index] = list.Get(index)
	}

	parts := []proto.Message{}

	for some := range slices.Chunk(items, most) {
		part := proto.CloneOf(request)
		part.Clear(field)

		target := part.Mutable(field).List()
		for _, item := range some {
			target.Append(item)
		}

		parts = append(parts, part)
	}

	return parts
}
