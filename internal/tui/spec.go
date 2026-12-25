package tui

import (
	"regexp"
	"strings"
	"unicode"
)

// The names of the messages that the Events API carries.
const (
	bootNotification   = "BootNotification"
	statusNotification = "StatusNotification"
	startTransaction   = "StartTransaction"
	meterValues        = "MeterValues"
	stopTransaction    = "StopTransaction"
	dataTransfer       = "DataTransfer"
	diagnosticsStatus  = "DiagnosticsStatusNotification"
	firmwareStatus     = "FirmwareStatusNotification"
	// The messages of the Security Whitepaper.
	securityEvent        = "SecurityEventNotification"
	logStatus            = "LogStatusNotification"
	signedFirmwareStatus = "SignedFirmwareStatusNotification"
)

// callRefused is the event of a CALL that the engine refused.
const callRefused = "CallRefused"

// Use cases of the Security Whitepaper.
const (
	retrieveLog          = "N01"
	secureFirmwareUpdate = "L01"
)

// specSite is the OCPP 1.6 spec with an anchor for each section.
const specSite = "https://aasanchez.github.io/ocpp.md/ocpp16.html#"

// specEntry is where the OCPP 1.6 spec or the Security Whitepaper describes
// a message.
type specEntry struct {
	// request is the section of the .req PDU.
	request string
	// section and title are the heading of the operation.
	section, title string
}

// commandSection returns the section of an operation that the Central
// System starts, in OCPP 1.6 or in the Security Whitepaper. It returns
// nothing when this program does not know the operation.
func commandSection(action string) string {
	return map[string]string{
		"CancelReservation":      "5.1",
		"ChangeAvailability":     "5.2",
		"ChangeConfiguration":    "5.3",
		"ClearCache":             "5.4",
		"ClearChargingProfile":   "5.5",
		dataTransfer:             "5.6",
		"GetCompositeSchedule":   "5.7",
		"GetConfiguration":       "5.8",
		"GetDiagnostics":         "5.9",
		"GetLocalListVersion":    "5.10",
		"RemoteStartTransaction": "5.11",
		"RemoteStopTransaction":  "5.12",
		"ReserveNow":             "5.13",
		"Reset":                  "5.14",
		"SendLocalList":          "5.15",
		"SetChargingProfile":     "5.16",
		"TriggerMessage":         "5.17",
		"UnlockConnector":        "5.18",
		"UpdateFirmware":         "5.19",

		"CertificateSigned":          "A02",
		"DeleteCertificate":          "M04",
		"ExtendedTriggerMessage":     "A02",
		"GetInstalledCertificateIds": "M03",
		"GetLog":                     retrieveLog,
		"InstallCertificate":         "M05",
		"SignedUpdateFirmware":       secureFirmwareUpdate,
	}[action]
}

// isUseCase tells that a section is a use case of the Security Whitepaper,
// such as M04. The sections of OCPP 1.6 are numbers.
func isUseCase(section string) bool {
	return section != "" && unicode.IsUpper(rune(section[0]))
}

// sectionName returns a section with the document that it is in.
func sectionName(section string) string {
	if isUseCase(section) {
		return "Security Whitepaper " + section
	}

	return "OCPP 1.6 section " + section
}

// url returns the address of the section of the operation.
func (e specEntry) url() string {
	anchor := strings.ReplaceAll(e.section, ".", "") + "-" + e.title
	if isUseCase(e.section) {
		// The heading of a use case is "A04 - Security Event Notification".
		anchor = e.section + " - " + e.title
	}

	return specSite + strings.ToLower(strings.ReplaceAll(anchor, " ", "-"))
}

// specOf returns the entry of a message. The entry of anything else, such
// as Disconnected, is empty.
func specOf(message string) specEntry {
	return map[string]specEntry{
		bootNotification:   {"6.3", "4.2", "Boot Notification"},
		statusNotification: {"6.47", "4.9", "Status Notification"},
		startTransaction:   {"6.45", "4.8", "Start Transaction"},
		meterValues:        {"6.31", "4.7", "Meter Values"},
		stopTransaction:    {"6.49", "4.10", "Stop Transaction"},
		dataTransfer:       {"6.15", "4.3", "Data Transfer"},
		diagnosticsStatus: {
			"6.17", "4.4", "Diagnostics Status Notification",
		},
		firmwareStatus: {
			"6.19", "4.5", "Firmware Status Notification",
		},
		securityEvent: {"A04", "A04", "Security Event Notification"},
		logStatus: {
			retrieveLog, retrieveLog, "Retrieve Log Information",
		},
		signedFirmwareStatus: {
			secureFirmwareUpdate, secureFirmwareUpdate,
			"Secure Firmware Update",
		},
	}[message]
}

// quoteOf returns what the section of the operation says, in Markdown and
// word for word.
func quoteOf(message string) string {
	if isUseCase(specOf(message).section) {
		return whitepaperQuoteOf(message)
	}

	return map[string]string{
		bootNotification: `
The Charge Point SHALL send a BootNotification.req PDU each time it boots or
reboots. Between the physical power-on/reboot and the successful completion
of a BootNotification, where Central System returns *Accepted* or *Pending*,
the Charge Point SHALL NOT send any other request to the Central System.`,
		statusNotification: `
A Charge Point sends a notification to the Central System to inform the
Central System about a status change or an error within the Charge Point.`,
		startTransaction: `
The Charge Point SHALL send a StartTransaction.req PDU to the Central System
to inform about a transaction that has been started.

The Central System MUST verify validity of the identifier in the
StartTransaction.req PDU, because the identifier might have been authorized
locally by the Charge Point using outdated information.`,
		meterValues: `
A Charge Point MAY sample the electrical meter or other sensor/transducer
hardware to provide extra information about its meter values. It is up to
the Charge Point to decide when it will send meter values.`,
		stopTransaction: `
When a transaction is stopped, the Charge Point SHALL send a
StopTransaction.req PDU, notifying to the Central System that the
transaction has stopped.

If a transaction is ended in a normal way (e.g. EV-driver presented his
identification to stop the transaction), the Reason element MAY be omitted
and the Reason SHOULD be assumed 'Local'.`,
		dataTransfer: `
If a Charge Point needs to send information to the Central System for a
function not supported by OCPP, it SHALL use the DataTransfer.req PDU.

If the recipient of the request has no implementation for the specific
vendorId it SHALL return a status ‘UnknownVendor’ and the data element SHALL
not be present.`,
		diagnosticsStatus: `
The Charge Point SHALL send a DiagnosticsStatusNotification.req PDU to
inform the Central System that the upload of diagnostics is busy or has
finished successfully or failed. The Charge Point SHALL only send the status
Idle after receipt of a TriggerMessage for a Diagnostics Status
Notification, when it is not busy uploading diagnostics.`,
		firmwareStatus: `
The Charge Point SHALL send a FirmwareStatusNotification.req PDU for
informing the Central System about the progress of the downloading and
installation of a firmware update. The Charge Point SHALL only send the
status Idle after receipt of a TriggerMessage for a Firmware Status
Notification, when it is not busy downloading/installing firmware.`,
	}[message]
}

// whitepaperQuoteOf is quoteOf for a use case of the Security Whitepaper.
func whitepaperQuoteOf(message string) string {
	return map[string]string{
		securityEvent: `
This use case allows the Charge Point to immediately inform the Central
System of changes in the system security.

The Charge Point SHALL inform the Central System of the security events by
sending a SecurityEventNotification.req, to the Central System.`,
		logStatus: `
The Charge Point uploads a log file and gives information about the status
of the upload by sending status notifications to the Central System.

Every LogStatusNotification.req that is sent for the upload of a specific
log SHALL contain the same requestId as the GetLog.req that started this log
upload.`,
		signedFirmwareStatus: `
The Charge Point SHALL send a SignedFirmwareStatusNotification.req message
to the Central System with this new status.

Every SignedFirmwareStatusNotification.req that is sent for a specific
firmware update SHALL contain the same requestId as the
SignedUpdateFirmware.req that started this firmware update.`,
	}[message]
}

// answerField returns the spec name of a field of an event, and whether it
// comes from the .conf. The other fields come from the .req.
func answerField(message, name string) (string, bool) {
	found, inAnswer := map[string]string{
		"BootNotification.status":        "status",
		"BootNotification.interval":      "interval",
		"StartTransaction.transactionId": "transactionId",
		"StartTransaction.idTagInfo":     "idTagInfo",
		"StopTransaction.idTagInfo":      "idTagInfo",
		"DataTransfer.status":            "status",
		"DataTransfer.responseData":      "data",
	}[message+"."+name]
	if !inAnswer {
		return name, false
	}

	return found, true
}

// keywords matches the words that RFC 2119 gives a meaning.
var keywords = regexp.MustCompile(
	`\b(MUST|SHALL|SHOULD|RECOMMENDED|MAY|OPTIONAL|REQUIRED)( NOT)?\b`,
)

// withStrongKeywords returns a quote with its RFC 2119 words in bold.
func withStrongKeywords(quote string) string {
	return keywords.ReplaceAllString(quote, "**$0**")
}
