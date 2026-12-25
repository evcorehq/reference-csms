package commandapi

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/evcorehq/ocppapi/ocpp201/command"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// itemsPerMessage is the Variable that holds the most items that one request
// may have. Its instance is the name of the operation.
const itemsPerMessage = "ItemsPerMessage"

// limitedList is the list of a request that ItemsPerMessage limits.
type limitedList struct {
	// component is the Component that has the Variable.
	component string
	// field is the proto field of the list.
	field protoreflect.Name
}

// limitedLists holds the operations of OCPP 2.0.1 whose list the CSMS may cut,
// because each item has a result of its own (B05.FR.11, B06.FR.05, N04.FR.09
// and N06.FR.04).
//
//nolint:gochecknoglobals // a read-only table
var limitedLists = map[string]limitedList{
	"SetVariables": {
		component: "DeviceDataCtrlr", field: "set_variable_data",
	},
	"GetVariables": {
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

// learn keeps the limits in the answer to GetVariables, a message of
// descriptor GetVariablesResponse. It ignores any other message.
func (l *limits) learn(stationID string, answer proto.Message) {
	response := new(command.GetVariablesResponse)

	name := answer.ProtoReflect().Descriptor().FullName()
	if name != response.ProtoReflect().Descriptor().FullName() {
		return
	}

	encoded, err := proto.Marshal(answer)
	if err != nil {
		return
	}

	// The two messages have one descriptor, so this cannot fail.
	_ = proto.Unmarshal(encoded, response)

	for _, result := range response.GetGetVariableResult() {
		action, limit := limitOf(result)
		if limit > noItems {
			l.values.Store(limitKey{
				stationID: strings.ToLower(stationID), action: action,
			}, limit)
		}
	}
}

// limitOf returns the operation and the limit that result reports, or 0 when
// it reports none.
func limitOf(result *types.GetVariableResultType) (string, int) {
	const accepted = types.
		GetVariableStatusEnumType_GET_VARIABLE_STATUS_ENUM_TYPE_ACCEPTED

	if result.GetAttributeStatus() != accepted ||
		!strings.EqualFold(result.GetVariable().GetName(), itemsPerMessage) {
		return "", noItems
	}

	limit, err := strconv.Atoi(result.GetAttributeValue())
	if err != nil {
		return "", noItems
	}

	return limitedAction(result), limit
}

// limitedAction returns the operation that the Variable of result limits, or ""
// when it limits none that the handler splits.
func limitedAction(result *types.GetVariableResultType) string {
	for action, list := range limitedLists {
		if strings.EqualFold(action, result.GetVariable().GetInstance()) &&
			strings.EqualFold(list.component, result.GetComponent().GetName()) {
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
