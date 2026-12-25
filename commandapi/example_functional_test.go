//go:build !unit && !integration

package commandapi_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/ocpp16/command"
	"github.com/evcorehq/reference-csms/commandapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// engine stands in for the engine's Command API: it accepts every Reset.
type engine struct {
	command.UnimplementedCommandServiceServer
}

func (engine) Reset(
	context.Context,
	*command.ResetRequest,
) (*command.ResetResponse, error) {
	return &command.ResetResponse{
		Status: command.ResetStatus_RESET_STATUS_ACCEPTED,
	}, nil
}

// stations stands in for the engine's Administration API: every station uses
// OCPP 1.6.
type stations struct {
	admin.UnimplementedAdministrationServiceServer
}

func (stations) GetStation(
	context.Context,
	*admin.GetStationRequest,
) (*admin.GetStationResponse, error) {
	station := new(admin.Station)
	station.Subprotocol = "ocpp1.6"

	return &admin.GetStationResponse{Station: station}, nil
}

// The operator asks the CSMS to soft-reset Charge Point CP001.
func ExampleNewHandler() {
	ctx := context.Background()

	listener, _ := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	server := grpc.NewServer()
	command.RegisterCommandServiceServer(server, engine{
		UnimplementedCommandServiceServer: command.
			UnimplementedCommandServiceServer{},
	})

	admin.RegisterAdministrationServiceServer(server, stations{
		UnimplementedAdministrationServiceServer: admin.
			UnimplementedAdministrationServiceServer{},
	})

	go func() { _ = server.Serve(listener) }()

	defer server.Stop()

	conn, _ := grpc.NewClient(
		listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	defer func() { _ = conn.Close() }()

	api := httptest.NewServer(
		commandapi.NewHandler(conn),
	)
	defer api.Close()

	request, _ := http.NewRequestWithContext(
		ctx, http.MethodPost, api.URL+"/stations/CP001/commands/Reset",
		strings.NewReader(`{"type":"Soft"}`),
	)

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		fmt.Println(err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	body, _ := io.ReadAll(response.Body)
	fmt.Print(response.StatusCode, " ", string(body))
	// Output: 200 {"status":"Accepted"}
}
