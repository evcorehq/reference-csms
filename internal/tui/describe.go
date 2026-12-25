package tui

import (
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
)

// summary is an event in a few words: the message, what its request says,
// what its answer says, and its color.
type summary struct {
	name  string
	parts []string
	reply []string
	ink   color.Color
}

// text returns the request and the answer in one line.
func (s summary) text() string {
	return strings.Join(slices.Concat(s.parts, s.reply), "   ")
}

// summarize returns an event in one line, with the words of the spec.
func (t *theme) summarize(event *events.Event) summary {
	switch body := event.GetBody().(type) {
	case *events.Event_Connected:
		return summary{
			name:  "Connected",
			parts: []string{clean(body.Connected.GetSubprotocol())},
			reply: nil,
			ink:   t.available,
		}
	case *events.Event_Disconnected:
		return summary{
			name:  "Disconnected",
			parts: disconnectedParts(body.Disconnected),
			reply: nil,
			ink:   t.off,
		}
	case *events.Event_BootNotification:
		return t.summarizeBoot(body.BootNotification)
	case *events.Event_StatusNotification:
		return t.summarizeStatus(body.StatusNotification)
	case *events.Event_StartTransaction:
		return t.summarizeStart(body.StartTransaction)
	case *events.Event_MeterValues:
		return t.summarizeMeter(body.MeterValues)
	case *events.Event_StopTransaction:
		return t.summarizeStop(body.StopTransaction)
	case *events.Event_DataTransfer:
		return summary{
			name: dataTransfer,
			parts: present(
				clean(body.DataTransfer.GetVendorId()),
				clean(body.DataTransfer.GetMessageId()),
			),
			reply: present(specName(body.DataTransfer.GetStatus())),
			ink:   t.text,
		}
	default:
		return t.summarizeProgress(event)
	}
}

// summarizeProgress returns an event about a refused CALL, an upload of
// diagnostics or an update of the firmware.
func (t *theme) summarizeProgress(event *events.Event) summary {
	switch body := event.GetBody().(type) {
	case *events.Event_CallRefused:
		return summary{
			name:  callRefused,
			parts: present(clean(body.CallRefused.GetAction())),
			reply: present(
				clean(body.CallRefused.GetErrorCode()),
				clean(body.CallRefused.GetErrorDescription()),
			),
			ink: t.faulted,
		}
	case *events.Event_DiagnosticsStatusNotification:
		status := body.DiagnosticsStatusNotification.GetStatus()

		return summary{
			name:  diagnosticsStatus,
			parts: present(specName(status)),
			reply: nil,
			ink: t.progress(
				status == events.DiagnosticsStatus_DIAGNOSTICS_STATUS_UPLOADED,
				status == events.
					DiagnosticsStatus_DIAGNOSTICS_STATUS_UPLOAD_FAILED,
			),
		}
	case *events.Event_FirmwareStatusNotification:
		status := body.FirmwareStatusNotification.GetStatus()

		return summary{
			name:  firmwareStatus,
			parts: present(specName(status)),
			reply: nil,
			ink: t.progress(
				status == events.FirmwareStatus_FIRMWARE_STATUS_INSTALLED,
				status == events.
					FirmwareStatus_FIRMWARE_STATUS_DOWNLOAD_FAILED ||
					status == events.
						FirmwareStatus_FIRMWARE_STATUS_INSTALLATION_FAILED,
			),
		}
	default:
		return t.summarizeSecurity(event)
	}
}

// The values of the status fields of the Security Whitepaper that end an
// upload or an update.
const (
	uploadLogUploaded = events.
				UploadLogStatusEnumType_UPLOAD_LOG_STATUS_ENUM_TYPE_UPLOADED
	uploadLogUploading = events.
				UploadLogStatusEnumType_UPLOAD_LOG_STATUS_ENUM_TYPE_UPLOADING
	uploadLogIdle = events.
			UploadLogStatusEnumType_UPLOAD_LOG_STATUS_ENUM_TYPE_IDLE
	signedFirmwareInstalled = events.
				FirmwareStatusEnumType_FIRMWARE_STATUS_ENUM_TYPE_INSTALLED
	//nolint:revive // the generated name is longer than a line
	signedFirmwareInvalid = events.
				FirmwareStatusEnumType_FIRMWARE_STATUS_ENUM_TYPE_INVALID_SIGNATURE
)

// summarizeSecurity returns an event of the Security Whitepaper.
func (t *theme) summarizeSecurity(event *events.Event) summary {
	switch body := event.GetBody().(type) {
	case *events.Event_SecurityEventNotification:
		security := body.SecurityEventNotification

		return summary{
			name: securityEvent,
			parts: present(
				clean(security.GetType()), clean(security.GetTechInfo()),
			),
			reply: nil, ink: t.waiting,
		}
	case *events.Event_LogStatusNotification:
		status := body.LogStatusNotification.GetStatus()

		return summary{
			name: logStatus, parts: present(specName(status)), reply: nil,
			ink: t.progress(
				status == uploadLogUploaded,
				status != uploadLogUploading && status != uploadLogIdle,
			),
		}
	case *events.Event_SignedFirmwareStatusNotification:
		status := body.SignedFirmwareStatusNotification.GetStatus()
		name := specName(status)

		return summary{
			name: signedFirmwareStatus, parts: present(name), reply: nil,
			ink: t.progress(
				status == signedFirmwareInstalled,
				status == signedFirmwareInvalid ||
					strings.HasSuffix(name, "Failed"),
			),
		}
	default:
		return summary{
			name: "Unknown event", parts: nil, reply: nil, ink: t.dim,
		}
	}
}

// present returns the texts that are not empty.
func present(texts ...string) []string {
	kept := make([]string, 0, len(texts))

	for _, text := range texts {
		if text != "" {
			kept = append(kept, text)
		}
	}

	return kept
}

// disconnectedParts returns the close code and the reason.
func disconnectedParts(closed *events.Disconnected) []string {
	return present(
		"close code "+strconv.FormatUint(uint64(closed.GetCode()), 10),
		clean(closed.GetReason()),
	)
}

func (t *theme) summarizeBoot(boot *events.BootNotification) summary {
	ink := t.available
	if boot.GetStatus() !=
		types.RegistrationStatus_REGISTRATION_STATUS_ACCEPTED {
		ink = t.waiting
	}

	return summary{
		name: bootNotification,
		parts: present(
			clean(boot.GetChargePointVendor()) + " " +
				clean(boot.GetChargePointModel()),
		),
		reply: present(specName(boot.GetStatus())),
		ink:   ink,
	}
}

func (t *theme) summarizeStatus(status *events.StatusNotification) summary {
	_, ink := t.status(status.GetStatus())

	errorCode := ""
	if status.GetErrorCode() !=
		types.ChargePointErrorCode_CHARGE_POINT_ERROR_CODE_NO_ERROR {
		errorCode = specName(status.GetErrorCode())
	}

	return summary{
		name: statusNotification,
		parts: present(
			connectorName(status.GetConnectorId()),
			specName(status.GetStatus()),
			errorCode,
			clean(status.GetInfo()),
		),
		reply: nil,
		ink:   ink,
	}
}

func (t *theme) summarizeStart(start *events.StartTransaction) summary {
	authorization := start.GetIdTagInfo().GetStatus()

	return summary{
		name: startTransaction,
		parts: present(
			connectorName(start.GetConnectorId()),
			"idTag "+clean(start.GetIdTag()),
		),
		reply: present(
			transactionName(start.GetTransactionId()),
			specName(authorization),
		),
		ink: t.authorization(authorization),
	}
}

func (t *theme) summarizeStop(stop *events.StopTransaction) summary {
	return summary{
		name: stopTransaction,
		parts: present(
			transactionName(stop.GetTransactionId()),
			"meterStop "+strconv.Itoa(int(stop.GetMeterStop()))+" Wh",
			specName(stop.GetReason()),
		),
		reply: present(specName(stop.GetIdTagInfo().GetStatus())),
		ink:   t.text,
	}
}

func (t *theme) summarizeMeter(meter *events.MeterValues) summary {
	return summary{
		name: meterValues,
		parts: append(
			[]string{connectorName(meter.GetConnectorId())},
			meterParts(meter.GetMeterValue())...,
		),
		reply: nil,
		ink:   t.charging,
	}
}

// maxMeterParts is the number of sampled values that a summary shows.
const maxMeterParts = 4

// meterParts returns the values of the last MeterValue, the overall ones
// first.
func meterParts(measured []*types.MeterValue) []string {
	if len(measured) == 0 {
		return nil
	}

	var overall, phases []string

	last := measured[len(measured)-1]
	for _, sampled := range last.GetSampledValue() {
		phase := specName(sampled.GetPhase())
		if phase == "" {
			overall = append(overall, sampledText(sampled))
		} else {
			phases = append(phases, phase+" "+sampledText(sampled))
		}
	}

	overall = append(overall, phases...)

	return overall[:min(len(overall), maxMeterParts)]
}

// sampledText returns a sampled value with its unit. SoC has its name too,
// because a percentage alone does not tell what it measures.
func sampledText(sampled *types.SampledValue) string {
	if sampled.GetFormat() == types.ValueFormat_VALUE_FORMAT_SIGNED_DATA {
		return "SignedData"
	}

	value := clean(sampled.GetValue())
	unit := specName(sampled.GetUnit())

	//nolint:exhaustive // only these need more than the value and its unit
	switch sampled.GetMeasurand() {
	case types.Measurand_MEASURAND_SOC:
		return "SoC " + value + "%"
	case types.Measurand_MEASURAND_UNSPECIFIED,
		types.Measurand_MEASURAND_ENERGY_ACTIVE_IMPORT_REGISTER:
		if unit == "" {
			unit = "Wh"
		}
	default:
		if unit == "" {
			return specName(sampled.GetMeasurand()) + " " + value
		}
	}

	return value + " " + unit
}

// progress returns the color of work that is done, that failed or that goes
// on.
func (t *theme) progress(isDone, hasFailed bool) color.Color {
	switch {
	case isDone:
		return t.available
	case hasFailed:
		return t.faulted
	default:
		return t.waiting
	}
}

// authorization returns the color of an AuthorizationStatus.
func (t *theme) authorization(status types.AuthorizationStatus) color.Color {
	if status == types.AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED {
		return t.available
	}

	return t.faulted
}

func connectorName(connectorID int32) string {
	return "connector " + strconv.Itoa(int(connectorID))
}

func transactionName(transactionID int32) string {
	return "transaction " + strconv.Itoa(int(transactionID))
}
