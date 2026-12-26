//go:build !unit && !integration

package commandapi_test

import (
	"maps"
	"net/http"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// rejectedConf is a .conf with the status Rejected.
const rejectedConf = `{"status":"Rejected"}`

// exchange is one operation: the .req and .conf payloads as the spec writes
// them, and as the Command API holds them, in protobuf JSON.
type exchange struct {
	req, protoReq   string
	conf, protoConf string
}

// securityExchanges holds the operations of the OCPP 1.6 Security Whitepaper
// (section 5 of the whitepaper).
func securityExchanges() map[string]exchange {
	const statusMember = `{"status":`

	const certificateHash = `"issuerNameHash":"ab","issuerKeyHash":"cd",` +
		`"serialNumber":"1f"}`

	return map[string]exchange{
		"DeleteCertificate": {
			req: `{"certificateHashData":{"hashAlgorithm":"SHA256",` +
				certificateHash + `}`,
			protoReq: `"certificateHashData":{"hashAlgorithm":` +
				`"HASH_ALGORITHM_ENUM_TYPE_SHA256",` + certificateHash,
			protoConf: statusMember +
				`"DELETE_CERTIFICATE_STATUS_ENUM_TYPE_NOT_FOUND"}`,
			conf: `{"status":"NotFound"}`,
		},
		"GetInstalledCertificateIds": {
			req: `{"certificateType":"CentralSystemRootCertificate"}`,
			protoReq: `"certificateType":"CERTIFICATE_USE_ENUM_TYPE_` +
				`CENTRAL_SYSTEM_ROOT_CERTIFICATE"`,
			protoConf: statusMember +
				`"GET_INSTALLED_CERTIFICATE_STATUS_ENUM_TYPE_ACCEPTED",` +
				`"certificateHashData":[{"hashAlgorithm":` +
				`"HASH_ALGORITHM_ENUM_TYPE_SHA512","issuerNameHash":"ab",` +
				`"issuerKeyHash":"cd","serialNumber":"1f"}]}`,
			conf: `{"certificateHashData":[{"hashAlgorithm":"SHA512",` +
				`"issuerKeyHash":"cd","issuerNameHash":"ab",` +
				`"serialNumber":"1f"}],"status":"Accepted"}`,
		},
		"GetLog": {
			req: `{"logType":"SecurityLog","requestId":3,` +
				`"log":{"remoteLocation":"https://example.com/log"}}`,
			protoReq: `"logType":"LOG_ENUM_TYPE_SECURITY_LOG",` +
				`"requestId":3,` +
				`"log":{"remoteLocation":"https://example.com/log"}`,
			protoConf: `{"status":"LOG_STATUS_ENUM_TYPE_ACCEPTED_CANCELED",` +
				`"filename":"security.log"}`,
			conf: `{"filename":"security.log","status":"AcceptedCanceled"}`,
		},
		"InstallCertificate": {
			req: `{"certificateType":"ManufacturerRootCertificate",` +
				`"certificate":"PEM"}`,
			protoReq: `"certificateType":"CERTIFICATE_USE_ENUM_TYPE_` +
				`MANUFACTURER_ROOT_CERTIFICATE","certificate":"PEM"`,
			protoConf: `{"status":"CERTIFICATE_STATUS_ENUM_TYPE_REJECTED"}`,
			conf:      rejectedConf,
		},
		"SignedUpdateFirmware": {
			req: `{"requestId":4,"firmware":{"location":` +
				`"https://example.com/fw","retrieveDateTime":` +
				`"2026-12-21T13:00:00Z","signingCertificate":"PEM",` +
				`"signature":"c2ln"}}`,
			protoReq: `"requestId":4,"firmware":{"location":` +
				`"https://example.com/fw","retrieveDateTime":` +
				`"2026-12-21T13:00:00Z","signingCertificate":"PEM",` +
				`"signature":"c2ln"}`,
			protoConf: statusMember +
				`"UPDATE_FIRMWARE_STATUS_ENUM_TYPE_INVALID_CERTIFICATE"}`,
			conf: `{"status":"InvalidCertificate"}`,
		},
	}
}

// renewalExchanges holds the operations that renew the certificate of a Charge
// Point (use cases A02 and A03 of the whitepaper).
func renewalExchanges() map[string]exchange {
	return map[string]exchange{
		"CertificateSigned": {
			req:      `{"certificateChain":"PEM"}`,
			protoReq: `"certificateChain":"PEM"`,
			protoConf: `{"status":` +
				`"CERTIFICATE_SIGNED_STATUS_ENUM_TYPE_REJECTED"}`,
			conf: rejectedConf,
		},
		"ExtendedTriggerMessage": {
			req: `{"requestedMessage":"SignChargePointCertificate"}`,
			protoReq: `"requestedMessage":"MESSAGE_TRIGGER_ENUM_TYPE_` +
				`SIGN_CHARGE_POINT_CERTIFICATE"`,
			protoConf: `{"status":` +
				`"TRIGGER_MESSAGE_STATUS_ENUM_TYPE_NOT_IMPLEMENTED"}`,
			conf: `{"status":"NotImplemented"}`,
		},
	}
}

// exchanges holds the operations of the Reservation, Local Auth List
// Management, Firmware Management and Remote Trigger profiles (OCPP 1.6,
// section 3.3).
func exchanges() map[string]exchange {
	return map[string]exchange{
		"CancelReservation": {
			req:       `{"reservationId":7}`,
			protoReq:  `"reservationId":7`,
			protoConf: `{"status":"CANCEL_RESERVATION_STATUS_REJECTED"}`,
			conf:      rejectedConf,
		},
		"GetDiagnostics": {
			req: `{"location":"ftp://example.com","retries":2,` +
				`"startTime":"2026-12-21T13:00:00Z"}`,
			protoReq: `"location":"ftp://example.com","retries":2,` +
				`"startTime":"2026-12-21T13:00:00Z"`,
			protoConf: `{"fileName":"cp.log"}`,
			conf:      `{"fileName":"cp.log"}`,
		},
		"GetLocalListVersion": {
			req:       emptyJSON,
			protoReq:  ``,
			protoConf: emptyJSON,
			conf:      `{"listVersion":0}`,
		},
		"ReserveNow": {
			req: `{"connectorId":1,"expiryDate":"2026-12-21T13:00:00Z",` +
				`"idTag":"A","parentIdTag":"P","reservationId":7}`,
			protoReq: `"connectorId":1,"expiryDate":"2026-12-21T13:00:00Z",` +
				`"idTag":"A","parentIdTag":"P","reservationId":7`,
			protoConf: `{"status":"RESERVATION_STATUS_OCCUPIED"}`,
			conf:      `{"status":"Occupied"}`,
		},
		"SendLocalList": {
			req: `{"listVersion":3,"localAuthorizationList":[{"idTag":"A",` +
				`"idTagInfo":{"status":"ConcurrentTx"}},{"idTag":"B"}],` +
				`"updateType":"Differential"}`,
			protoReq: `"listVersion":3,"localAuthorizationList":[{"idTag":` +
				`"A","idTagInfo":{"status":` +
				`"AUTHORIZATION_STATUS_CONCURRENT_TX"}},{"idTag":"B"}],` +
				`"updateType":"UPDATE_TYPE_DIFFERENTIAL"`,
			protoConf: `{"status":"UPDATE_STATUS_VERSION_MISMATCH"}`,
			conf:      `{"status":"VersionMismatch"}`,
		},
		"TriggerMessage": {
			req: `{"requestedMessage":"DiagnosticsStatusNotification"}`,
			protoReq: `"requestedMessage":` +
				`"MESSAGE_TRIGGER_DIAGNOSTICS_STATUS_NOTIFICATION"`,
			protoConf: `{"status":"TRIGGER_MESSAGE_STATUS_NOT_IMPLEMENTED"}`,
			conf:      `{"status":"NotImplemented"}`,
		},
		"UpdateFirmware": {
			req: `{"location":"https://example.com/fw",` +
				`"retrieveDate":"2026-12-21T13:00:00Z"}`,
			protoReq: `"location":"https://example.com/fw",` +
				`"retrieveDate":"2026-12-21T13:00:00Z"`,
			protoConf: emptyJSON,
			conf:      emptyJSON,
		},
	}
}

// smartChargingExchanges holds the operations of the Smart Charging profile
// (OCPP 1.6, sections 5.5, 5.7 and 5.16). A decimal is a number in the spec
// and text in the Command API.
func smartChargingExchanges() map[string]exchange {
	return map[string]exchange{
		"ClearChargingProfile": {
			req: `{"connectorId":0,` +
				`"chargingProfilePurpose":"ChargePointMaxProfile"}`,
			protoReq: `"connectorId":0,"chargingProfilePurpose":` +
				`"CHARGING_PROFILE_PURPOSE_TYPE_CHARGE_POINT_MAX_PROFILE"`,
			protoConf: `{"status":"CLEAR_CHARGING_PROFILE_STATUS_UNKNOWN"}`,
			conf:      `{"status":"Unknown"}`,
		},
		"GetCompositeSchedule": {
			req: `{"connectorId":1,"duration":300,"chargingRateUnit":"A"}`,
			protoReq: `"connectorId":1,"duration":300,` +
				`"chargingRateUnit":"CHARGING_RATE_UNIT_TYPE_A"`,
			protoConf: `{"status":"GET_COMPOSITE_SCHEDULE_STATUS_ACCEPTED",` +
				`"connectorId":1,"scheduleStart":"2026-12-25T10:00:00Z",` +
				`"chargingSchedule":{"chargingRateUnit":` +
				`"CHARGING_RATE_UNIT_TYPE_A","minChargingRate":"6.1",` +
				`"chargingSchedulePeriod":[{"startPeriod":0,"limit":"8"}]}}`,
			conf: `{"chargingSchedule":{"chargingRateUnit":"A",` +
				`"chargingSchedulePeriod":[{"limit":8,"startPeriod":0}],` +
				`"minChargingRate":6.1},"connectorId":1,` +
				`"scheduleStart":"2026-12-25T10:00:00Z",` +
				`"status":"Accepted"}`,
		},
		"SetChargingProfile": {
			req: `{"connectorId":1,"csChargingProfiles":{` +
				`"chargingProfileId":7,"stackLevel":0,` +
				`"chargingProfilePurpose":"TxDefaultProfile",` +
				`"chargingProfileKind":"Relative","chargingSchedule":{` +
				`"chargingRateUnit":"A","chargingSchedulePeriod":[` +
				`{"startPeriod":0,"limit":16.5}]}}}`,
			protoReq: `"connectorId":1,"csChargingProfiles":{` +
				`"chargingProfileId":7,"stackLevel":0,` +
				`"chargingProfilePurpose":` +
				`"CHARGING_PROFILE_PURPOSE_TYPE_TX_DEFAULT_PROFILE",` +
				`"chargingProfileKind":` +
				`"CHARGING_PROFILE_KIND_TYPE_RELATIVE",` +
				`"chargingSchedule":{"chargingRateUnit":` +
				`"CHARGING_RATE_UNIT_TYPE_A","chargingSchedulePeriod":[` +
				`{"startPeriod":0,"limit":"16.5"}]}}`,
			protoConf: `{"status":"CHARGING_PROFILE_STATUS_NOT_SUPPORTED"}`,
			conf:      `{"status":"NotSupported"}`,
		},
	}
}

func TestSmartChargingOperations(t *testing.T) {
	t.Parallel()

	for action, want := range smartChargingExchanges() {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			checkExchange(t, ocpp16, action, want)
		})
	}
}

// Each operation passes its .req to the engine's RPC of the same name, and
// its .conf comes back as the spec writes it.
func TestOtherProfiles(t *testing.T) {
	t.Parallel()

	for action, want := range exchanges() {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			checkExchange(t, ocpp16, action, want)
		})
	}
}

func TestSecurityOperations(t *testing.T) {
	t.Parallel()

	all := securityExchanges()
	maps.Copy(all, renewalExchanges())

	for action, want := range all {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			checkExchange(t, ocpp16, action, want)
		})
	}
}

// checkExchange sends the .req of action and checks what the engine got and
// what the API answered.
func checkExchange(
	t *testing.T, version, action string, want exchange,
) {
	t.Helper()

	engine := newEngine(version, want.protoConf)

	code, body := post(t, engine, http.MethodPost, stationPath+action, want.req)
	if code != http.StatusOK || body != want.conf+newline {
		t.Fatalf("answer = %d %q; want 200 %q", code, body, want.conf)
	}

	if engine.method != action {
		t.Errorf("engine got %s; want %s", engine.method, action)
	}

	wantRequest := engine.request.ProtoReflect().New().Interface()

	err := protojson.Unmarshal(
		[]byte(`{`+want.protoReq+`}`), wantRequest,
	)
	if err != nil {
		t.Fatal(err)
	}

	reflected := wantRequest.ProtoReflect()
	reflected.Set(
		reflected.Descriptor().Fields().ByName("station_id"),
		protoreflect.ValueOfString(stationID),
	)

	if !proto.Equal(engine.request, wantRequest) {
		t.Errorf("engine got %v; want %v", engine.request, wantRequest)
	}
}

// exchanges201 holds operations of OCPP 2.0.1 and 2.1. Their fields differ in
// what the payload converter does: enumerations, nested objects, a
// decimal, customData, an empty list and an enumeration that is not set.
func exchanges201() map[string]exchange {
	const notFound = "GET_INSTALLED_CERTIFICATE_STATUS_ENUM_TYPE_NOT_FOUND"

	return map[string]exchange{
		"SetVariables": {
			req: `{"setVariableData":[{"attributeType":"Target",` +
				`"attributeValue":"5","component":{"name":"OCPPCommCtrlr",` +
				`"customData":{"vendorId":"com.example","n":1.50}},` +
				`"variable":{"name":"HeartbeatInterval"}}]}`,
			protoReq: `"setVariableData":[{"attributeType":` +
				`"ATTRIBUTE_ENUM_TYPE_TARGET","attributeValue":"5",` +
				`"component":{"name":"OCPPCommCtrlr","customData":` +
				`"{\"n\":1.50,\"vendorId\":\"com.example\"}"},` +
				`"variable":{"name":"HeartbeatInterval"}}]`,
			protoConf: `{"setVariableResult":[{"attributeStatus":` +
				`"SET_VARIABLE_STATUS_ENUM_TYPE_REBOOT_REQUIRED",` +
				`"component":{"name":"OCPPCommCtrlr"},` +
				`"variable":{"name":"HeartbeatInterval"}}],` +
				`"customData":"{\"vendorId\":\"com.example\"}"}`,
			conf: `{"customData":{"vendorId":"com.example"},` +
				`"setVariableResult":[{"attributeStatus":"RebootRequired",` +
				`"component":{"name":"OCPPCommCtrlr"},` +
				`"variable":{"name":"HeartbeatInterval"}}]}`,
		},
		"CostUpdated": {
			req:       `{"totalCost":12.340,"transactionId":"T1"}`,
			protoReq:  `"totalCost":"12.340","transactionId":"T1"`,
			protoConf: emptyJSON,
			conf:      emptyJSON,
		},
		"SetChargingProfile": {
			req: `{"chargingProfile":{"chargingProfileKind":"Relative",` +
				`"chargingProfilePurpose":"TxProfile","chargingSchedule":[` +
				`{"chargingRateUnit":"A","chargingSchedulePeriod":[` +
				`{"limit":6.0,"startPeriod":0}],"id":1}],"id":3,` +
				`"stackLevel":0,"transactionId":"T1"},"evseId":1}`,
			protoReq: `"chargingProfile":{"chargingProfileKind":` +
				`"CHARGING_PROFILE_KIND_ENUM_TYPE_RELATIVE",` +
				`"chargingProfilePurpose":` +
				`"CHARGING_PROFILE_PURPOSE_ENUM_TYPE_TX_PROFILE",` +
				`"chargingSchedule":[{"chargingRateUnit":` +
				`"CHARGING_RATE_UNIT_ENUM_TYPE_A",` +
				`"chargingSchedulePeriod":[{"limit":"6.0",` +
				`"startPeriod":0}],"id":1}],"id":3,"stackLevel":0,` +
				`"transactionId":"T1"},"evseId":1`,
			protoConf: `{"status":"CHARGING_PROFILE_STATUS_ENUM_TYPE_REJECTED"}`,
			conf:      rejectedConf,
		},
		"GetInstalledCertificateIds": {
			req:       emptyJSON,
			protoReq:  ``,
			protoConf: `{"status":"` + notFound + `"}`,
			conf:      `{"status":"NotFound"}`,
		},
	}
}

// A station whose last connection used OCPP 2.0.1 or 2.1 gets the commands of
// that version. The two have the same payloads here.
func TestOCPP2(t *testing.T) {
	t.Parallel()

	for action, want := range exchanges201() {
		for _, version := range []string{ocpp201, ocpp21} {
			t.Run(version+" "+action, func(t *testing.T) {
				t.Parallel()
				checkExchange(t, version, action, want)
			})
		}
	}
}
