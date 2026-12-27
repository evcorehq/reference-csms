//go:build !unit && !integration

package ocpp201_test

import (
	"context"
	"fmt"

	apidecider "github.com/evcorehq/ocppapi/ocpp201/decider"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/decider"
	"github.com/evcorehq/reference-csms/decider/ocpp201"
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

	server := ocpp201.NewServer(
		decider.New(&tokens, new(boot.MemoryStore)), ocpp201.Services{},
	)

	for _, idToken := range []string{"04a2b3c4", "FFFFFFFF"} {
		request := new(messages.AuthorizeRequest)
		request.IdToken = new(types.IdTokenType)
		request.IdToken.IdToken = idToken
		request.IdToken.Type = types.
			IdTokenEnumType_ID_TOKEN_ENUM_TYPE_ISO14443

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
