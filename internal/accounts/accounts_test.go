//go:build !functional && !integration

package accounts_test

import (
	"slices"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/internal/accounts"
	"github.com/evcorehq/reference-csms/token"
)

func TestRead(t *testing.T) {
	t.Parallel()

	got, err := accounts.Read(token.Account{
		Tariff:         `{"tariffId":"T1","currency":"EUR"}`,
		EnergyTransfer: "AC_three_phase,AC_BPT",
	})

	want := []types.EnergyTransferModeEnumType{
		types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_AC_THREE_PHASE,
		types.EnergyTransferModeEnumType_ENERGY_TRANSFER_MODE_ENUM_TYPE_AC_BPT,
	}
	if err != nil || got.Tariff.GetTariffId() != "T1" ||
		!slices.Equal(got.Modes, want) {
		t.Errorf("Read = %v, %v; want tariff T1 and %v", got, err, want)
	}

	got, err = accounts.Read(token.Account{})
	if err != nil || got.Tariff != nil || got.Modes != nil {
		t.Errorf("Read of no account = %v, %v; want nothing", got, err)
	}
}

func TestRead_Invalid(t *testing.T) {
	t.Parallel()

	for _, account := range []token.Account{
		{Tariff: "{"},
		{Tariff: `{"currency":"EUR"}`},
		{Tariff: `{"tariffId":"T1"}`},
		{Tariff: `{"tariffId":"T1","currency":"EUR","other":1}`},
		// I08.FR.09.
		{Tariff: `{"tariffId":"T1","currency":"EUR",` +
			`"validFrom":"2026-12-25T10:00:00Z"}`},
		{EnergyTransfer: "steam"},
		{EnergyTransfer: "AC_BPT,"},
	} {
		got, err := accounts.Read(account)
		if err == nil {
			t.Errorf("Read(%v) = %v; want an error", account, got)
		}
	}
}
