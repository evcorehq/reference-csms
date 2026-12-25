//go:build !unit && !integration

package commandapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/ocpp201/command"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	"github.com/evcorehq/reference-csms/commandapi"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

// limitedStation is an engine with a Charging Station that reports attribute
// as the value of ItemsPerMessage. It keeps the ids of each
// ClearVariableMonitoringRequest, and answers Accepted for each id.
type limitedStation struct {
	grpc.ClientConnInterface

	err       error
	attribute string
	instance  string
	requests  [][]int32
}

func (s *limitedStation) Invoke(
	_ context.Context,
	method string,
	args, reply any,
	_ ...grpc.CallOption,
) error {
	if station, ok := reply.(*admin.GetStationResponse); ok {
		station.Station = new(admin.Station)
		station.Station.Subprotocol = ocpp201

		return nil
	}

	if path.Base(method) == "GetVariables" {
		return copyTo(reply, s.limit())
	}

	request := new(command.ClearVariableMonitoringRequest)

	err := copyTo(request, args)
	if err != nil {
		return err
	}

	s.requests = append(s.requests, request.GetId())

	if len(s.requests) > firstRequest && s.err != nil {
		return s.err
	}

	return copyTo(reply, cleared(request.GetId()))
}

// limit is the answer to GetVariables.
func (s *limitedStation) limit() *command.GetVariablesResponse {
	const accepted = types.
		GetVariableStatusEnumType_GET_VARIABLE_STATUS_ENUM_TYPE_ACCEPTED

	result := new(types.GetVariableResultType)
	result.AttributeStatus = accepted
	result.AttributeValue = &s.attribute
	result.Component = new(types.ComponentType)
	result.Component.Name = "monitoringCtrlr"
	result.Variable = new(types.VariableType)
	result.Variable.Name = "ItemsPerMessage"
	result.Variable.Instance = &s.instance

	answer := new(command.GetVariablesResponse)
	answer.GetVariableResult = []*types.GetVariableResultType{result}

	return answer
}

// cleared is the answer to ClearVariableMonitoring for the ids.
func cleared(ids []int32) *command.ClearVariableMonitoringResponse {
	const accepted = types.
		ClearMonitoringStatusEnumType_CLEAR_MONITORING_STATUS_ENUM_TYPE_ACCEPTED

	answer := new(command.ClearVariableMonitoringResponse)

	for _, monitor := range ids {
		result := new(types.ClearMonitoringResultType)
		result.Id = monitor
		result.Status = accepted
		answer.ClearMonitoringResult = append(
			answer.ClearMonitoringResult, result,
		)
	}

	return answer
}

// copyTo copies the content of the message source to target.
func copyTo(target, source any) error {
	message, isTarget := target.(proto.Message)
	from, isSource := source.(proto.Message)

	if !isTarget || !isSource {
		return errNoAnswer
	}

	encoded, err := proto.Marshal(from)
	if err != nil {
		return err //nolint:wrapcheck // a fake
	}

	return proto.Unmarshal(encoded, message) //nolint:wrapcheck // a fake
}

// firstRequest is the number of requests before the one that fails.
const firstRequest = 1

const readLimit = `{"getVariableData":[{"component":{"name":` +
	`"MonitoringCtrlr"},"variable":{"name":"ItemsPerMessage",` +
	`"instance":"ClearVariableMonitoring"}}]}`

// clearFive asks for the limit, then to clear five monitors, and returns the
// second answer.
func clearFive(t *testing.T, station *limitedStation) (int, string) {
	t.Helper()

	handler := commandapi.NewHandler(station)

	code, body := serve(
		t, handler, http.MethodPost, stationPath+"GetVariables", readLimit,
	)
	if code != http.StatusOK {
		t.Fatalf("GetVariables = %d %s", code, body)
	}

	return serve(t, handler, http.MethodPost,
		stationPath+"ClearVariableMonitoring", `{"id":[1,2,3,4,5]}`)
}

// The CSMS sends no more ids in one request than the station reported
// (N06.FR.04), and answers the results of all of them.
func TestItemsPerMessage(t *testing.T) {
	t.Parallel()

	const (
		clearing = "ClearVariableMonitoring"
		two      = "2"
	)

	all := [][]int32{{1, 2, 3, 4, 5}} //nolint:revive // ids

	for _, test := range []struct {
		attribute, instance string
		want                [][]int32
	}{
		{two, clearing, [][]int32{{1, 2}, {3, 4}, {5}}}, //nolint:revive // ids
		{"5", clearing, all},
		{"0", clearing, all},
		{"many", clearing, all},
		{two, "SetVariableMonitoring", all},
		{two, "GetReport", all},
	} {
		station := &limitedStation{
			ClientConnInterface: nil,
			err:                 nil,
			attribute:           test.attribute,
			instance:            test.instance,
			requests:            nil,
		}

		code, body := clearFive(t, station)
		if code != http.StatusOK ||
			!reflect.DeepEqual(station.requests, test.want) {
			t.Errorf("limit %s of %s: %d, requests %v; want %v",
				test.attribute, test.instance, code, station.requests,
				test.want)
		}

		checkCleared(t, body)
	}
}

// checkCleared checks that body holds the results of the ids 1 to 5.
func checkCleared(t *testing.T, body string) {
	t.Helper()

	type result struct {
		Status string `json:"status"`
		ID     int    `json:"id"`
	}

	var answer struct {
		Results []result `json:"clearMonitoringResult"`
	}

	err := json.Unmarshal([]byte(body), &answer)
	if err != nil {
		t.Fatal(err)
	}

	got := make([]string, len(answer.Results))
	for index, one := range answer.Results {
		got[index] = strconv.Itoa(one.ID) + one.Status
	}

	const want = "1Accepted 2Accepted 3Accepted 4Accepted 5Accepted"
	if strings.Join(got, " ") != want {
		t.Errorf("results = %v, want %s", got, want)
	}
}

// The answer is the error of the first request that fails, and no request
// follows it.
func TestItemsPerMessage_error(t *testing.T) {
	t.Parallel()

	const untilError = 2

	station := &limitedStation{
		ClientConnInterface: nil,
		err:                 errNoAnswer,
		attribute:           "2",
		instance:            "ClearVariableMonitoring",
		requests:            nil,
	}

	code, _ := clearFive(t, station)
	if code != http.StatusBadGateway || len(station.requests) != untilError {
		t.Errorf("status %d after %d requests; want 502 after %d",
			code, len(station.requests), untilError)
	}
}
