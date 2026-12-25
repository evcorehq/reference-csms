//go:build !functional && !integration

package engineapi_test

import (
	"fmt"

	"github.com/evcorehq/ocppapi/ocpp16/command"
	"github.com/evcorehq/reference-csms/engineapi"
)

// A program usually passes os.Getenv. This example passes a fixed map.
func ExampleDial() {
	values := map[string]string{
		"OCPP_ENGINE_API_TOKEN": "0123456789abcdef0123456789abcdef",
	}

	conn, err := engineapi.Dial(engineapi.FromEnvironment(
		func(name string) string { return values[name] },
	))
	if err != nil {
		fmt.Println(err)

		return
	}

	// Send commands to the stations with this client.
	_ = command.NewCommandServiceClient(conn)

	fmt.Println(conn.Target())
	fmt.Println(conn.Close())
	// Output:
	// localhost:8080
	// <nil>
}
