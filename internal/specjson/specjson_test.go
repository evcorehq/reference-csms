//go:build !functional && !integration

package specjson_test

import (
	"testing"

	command16 "github.com/evcorehq/ocppapi/ocpp16/command"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/reference-csms/internal/specjson"
	"google.golang.org/protobuf/proto"
)

// A payload that is read and written again stays the same: its enumerations,
// its decimals and its customData.
func TestReadWrite(t *testing.T) {
	t.Parallel()

	for payload, message := range map[string]proto.Message{
		`{"status":"Accepted"}`: new(command16.ResetResponse),
		`{"certificateHashData":[{"hashAlgorithm":"SHA512",` +
			`"issuerKeyHash":"cd","issuerNameHash":"ab",` +
			`"serialNumber":"1f"}],"status":"Accepted"}`: new(
			command16.GetInstalledCertificateIdsResponse,
		),
		`{"customData":{"vendorId":"com.example","x":[1]},` +
			`"totalCost":12.50,` +
			`"transactionLimit":{"maxEnergy":10000,"maxTime":60}}`: new(
			messages.TransactionEventResponse,
		),
		`{"allowedEnergyTransfer":["AC_three_phase","DC_BPT"],` +
			`"idTokenInfo":{"status":"NoCredit"}}`: new(
			messages.AuthorizeResponse,
		),
	} {
		err := specjson.Read([]byte(payload), message)
		if err != nil {
			t.Errorf("Read(%s) = %v; want nil", payload, err)

			continue
		}

		got, err := specjson.Write(message)
		if err != nil || string(got) != payload {
			t.Errorf("Write = %s, %v; want %s", got, err, payload)
		}
	}
}

func TestRead_Invalid(t *testing.T) {
	t.Parallel()

	for _, body := range []string{
		"", "{", "[]", "null", `{"idToken":{}} {}`, `{"other":1}`,
		`{"idTokenInfo":{"status":"accepted"}}`,
		`{"idTokenInfo":{"status":1}}`,
		`{"allowedEnergyTransfer":"AC_BPT"}`,
	} {
		err := specjson.Read([]byte(body), new(messages.AuthorizeResponse))
		if err == nil {
			t.Errorf("Read(%s) = nil; want an error", body)
		}
	}
}

// A message without a required enumeration cannot be a payload.
func TestWrite_Unset(t *testing.T) {
	t.Parallel()

	_, err := specjson.Write(new(command16.ResetResponse))
	if err == nil {
		t.Error("Write without a status = nil; want an error")
	}

	answer := new(command16.GetInstalledCertificateIdsResponse)
	answer.Status = command16.
		GetInstalledCertificateStatusEnumType_GET_INSTALLED_CERTIFICATE_STATUS_ENUM_TYPE_ACCEPTED
	answer.CertificateHashData = []*command16.CertificateHashDataType{{}}

	_, err = specjson.Write(answer)
	if err == nil {
		t.Error("Write without a hashAlgorithm = nil; want an error")
	}
}
