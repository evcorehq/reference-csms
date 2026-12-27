//go:build !functional && !integration

package specjson_test

import (
	"testing"

	command16 "github.com/evcorehq/ocppapi/ocpp16/command"
	messages201 "github.com/evcorehq/ocppapi/ocpp201/messages"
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

// A message of OCPP 2.0.1 has its place in OCPP 2.1, where the type of an
// idToken is a text. A value that is not in both versions has none.
func TestConvert(t *testing.T) {
	t.Parallel()

	const payload = `{"certificate":"PEM","idToken":{"idToken":"A1",` +
		`"type":"eMAID"}}`

	from := new(messages201.AuthorizeRequest)

	err := specjson.Read([]byte(payload), from)
	if err != nil {
		t.Fatal(err)
	}

	target := new(messages.AuthorizeRequest)

	err = specjson.Convert(from, target)
	if err != nil || target.GetIdToken().GetType() != "eMAID" ||
		target.GetCertificate() != "PEM" {
		t.Errorf("Convert = %v, %v; want %s", target, err, payload)
	}

	target.GetIdToken().Type = "DirectPayment"

	err = specjson.Convert(target, from)
	if err == nil {
		t.Error("Convert of a type that OCPP 2.0.1 does not have = nil")
	}

	err = specjson.Convert(new(command16.ResetResponse), from)
	if err == nil {
		t.Error("Convert of a message without its status = nil")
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
