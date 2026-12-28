// Package accounts reads the account of a token for the messages of OCPP 2.1.
//
// The token API stores the tariff of a driver as the JSON of the spec, and the
// energy transfers as a list with commas. [Read] checks them and returns the
// types of ocppapi, which the Decider sends in its AuthorizeResponse.
package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/internal/specjson"
	"github.com/evcorehq/reference-csms/token"
)

// errIncompleteTariff reports a tariff without its two required members, or
// with the one that a tariff of a driver does not have.
var errIncompleteTariff = errors.New(
	"tariff: needs tariffId and currency, and has no validFrom",
)

// Driver holds the part of an AuthorizeResponse that comes from the account.
type Driver struct {
	// Tariff is the tariff of the driver, or nil.
	Tariff *types.TariffType
	// Modes holds the energy transfers that the driver may use, or none.
	Modes []types.EnergyTransferModeEnumType
}

// Read returns the tariff and the energy transfers of account. It returns an
// error when one of them is not as the spec writes it, or when the tariff has a
// validFrom (I08.FR.09).
func Read(account token.Account) (Driver, error) {
	fields := map[string]any{}

	if account.Tariff != "" {
		fields["tariff"] = json.RawMessage(account.Tariff)
	}

	if account.EnergyTransfer != "" {
		fields["allowedEnergyTransfer"] = strings.Split(
			account.EnergyTransfer, ",",
		)
	}

	body, err := json.Marshal(fields)
	if err != nil {
		return Driver{}, fmt.Errorf("tariff: %w", err)
	}

	response := new(messages.AuthorizeResponse)

	err = specjson.Read(body, response)
	if err != nil {
		return Driver{}, fmt.Errorf("account: %w", err)
	}

	tariff := response.GetTariff()
	if tariff != nil && (tariff.GetTariffId() == "" ||
		tariff.GetCurrency() == "" || tariff.GetValidFrom() != nil) {
		return Driver{}, errIncompleteTariff
	}

	return Driver{
		Tariff: tariff, Modes: response.GetAllowedEnergyTransfer(),
	}, nil
}
