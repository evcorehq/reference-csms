//go:build !functional && !integration

package tui

import (
	"testing"

	"github.com/evcorehq/ocppapi/ocpp16/command"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestSpecName(t *testing.T) {
	t.Parallel()

	tests := map[string]protoreflect.Enum{
		"":            types.Phase_PHASE_UNSPECIFIED,
		"?":           types.ChargePointStatus(99),
		"SuspendedEV": types.ChargePointStatus_CHARGE_POINT_STATUS_SUSPENDED_EV,
		"SuspendedEVSE": types.
			ChargePointStatus_CHARGE_POINT_STATUS_SUSPENDED_EVSE,
		"NoError": types.
			ChargePointErrorCode_CHARGE_POINT_ERROR_CODE_NO_ERROR,
		"EVDisconnected": types.Reason_REASON_EV_DISCONNECTED,
		"DeAuthorized":   types.Reason_REASON_DE_AUTHORIZED,
		"ConcurrentTx": types.
			AuthorizationStatus_AUTHORIZATION_STATUS_CONCURRENT_TX,
		"Energy.Active.Import.Register": types.
			Measurand_MEASURAND_ENERGY_ACTIVE_IMPORT_REGISTER,
		"SoC":             types.Measurand_MEASURAND_SOC,
		"RPM":             types.Measurand_MEASURAND_RPM,
		"Sample.Periodic": types.ReadingContext_READING_CONTEXT_SAMPLE_PERIODIC,
		"L1-N":            types.Phase_PHASE_L1_N,
		"L1-L2":           types.Phase_PHASE_L1_L2,
		"kWh":             types.UnitOfMeasure_UNIT_OF_MEASURE_KWH,
		"varh":            types.UnitOfMeasure_UNIT_OF_MEASURE_VARH,
		"W":               types.UnitOfMeasure_UNIT_OF_MEASURE_W,
		"kVA":             types.UnitOfMeasure_UNIT_OF_MEASURE_KVA,
		"Celsius":         types.UnitOfMeasure_UNIT_OF_MEASURE_CELSIUS,
		"SHA256": command.
			HashAlgorithmEnumType_HASH_ALGORITHM_ENUM_TYPE_SHA256,
		"%": types.UnitOfMeasure_UNIT_OF_MEASURE_PERCENT,
	}

	for want, value := range tests {
		if got := specName(value); got != want {
			t.Errorf("specName(%v) = %q, want %q", value, got, want)
		}
	}
}
