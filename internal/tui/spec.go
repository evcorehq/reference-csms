package tui

import (
	"regexp"
	"strings"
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
)

// specSite is the OCPP 1.6 spec with an anchor for each section.
const specSite = "https://aasanchez.github.io/ocpp.md/ocpp16.html#"

// specEntry is where the OCPP 1.6 spec describes a message.
type specEntry struct {
	// request is the section of the .req PDU.
	request string
	// section and title are the heading of the operation.
	section, title string
}

// commandSection returns the section of an operation that the Central
// System starts, or nothing when this program does not know it.
func commandSection(action string) string {
	return map[string]string{
		"CancelReservation":      "5.1",
		"ChangeAvailability":     "5.2",
		"ChangeConfiguration":    "5.3",
		"ClearCache":             "5.4",
		dataTransfer:             "5.6",
		"GetConfiguration":       "5.8",
		"GetDiagnostics":         "5.9",
		"GetLocalListVersion":    "5.10",
		"RemoteStartTransaction": "5.11",
		"RemoteStopTransaction":  "5.12",
		"ReserveNow":             "5.13",
		"Reset":                  "5.14",
		"SendLocalList":          "5.15",
		"TriggerMessage":         "5.17",
		"UnlockConnector":        "5.18",
		"UpdateFirmware":         "5.19",
	}[action]
}

// url returns the address of the section of the operation.
func (e specEntry) url() string {
	return specSite + strings.ReplaceAll(e.section, ".", "") + "-" +
		strings.ToLower(strings.ReplaceAll(e.title, " ", "-"))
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
	}[message]
}

// quoteOf returns what the section of the operation says, in Markdown and
// word for word.
func quoteOf(message string) string {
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
