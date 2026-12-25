//go:build !unit && !integration

package ocpp21_test

import (
	"context"
	"fmt"

	apidecider "github.com/evcorehq/ocppapi/ocpp21/decider"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/decider/ocpp21"
	"github.com/evcorehq/reference-csms/token"
)

// The engine asks the reference CSMS whether an idToken may charge. A program
// registers the Server on a grpc.Server with
// apidecider.RegisterDeciderServiceServer; here it is called directly.
func ExampleServer_Authorize() {
	ctx := context.Background()

	var tokens token.MemoryStore

	_ = tokens.Put(ctx, token.Token{
		ID:      "04A2B3C4",
		Status:  token.StatusAccepted,
		GroupID: "FLEET",
		Account: token.Account{},
	})

	server := ocpp21.NewServer(
		decider.New(&tokens, new(boot.MemoryStore)), ocpp21.Services{},
	)

	for _, idToken := range []string{"04a2b3c4", "FFFFFFFF"} {
		request := new(messages.AuthorizeRequest)
		request.IdToken = new(types.IdTokenType)
		request.IdToken.IdToken = idToken
		request.IdToken.Type = "ISO14443"

		answer, err := server.Authorize(ctx, &apidecider.AuthorizeRequest{
			StationId: "CS001",
			Request:   request,
		})
		if err != nil {
			fmt.Println(err)

			return
		}

		info := answer.GetResponse().GetIdTokenInfo()
		fmt.Println(
			idToken, info.GetStatus(), info.GetGroupIdToken().GetIdToken(),
		)
	}
	// Output:
	// 04a2b3c4 AUTHORIZATION_STATUS_ENUM_TYPE_ACCEPTED FLEET
	// FFFFFFFF AUTHORIZATION_STATUS_ENUM_TYPE_UNKNOWN
}
