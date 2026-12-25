package cost

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
)

// ErrInvalidPrice is returned by [NewTariff] for a text that is no price.
var ErrInvalidPrice = errors.New("cost: not a price")

// decimals is the number of digits after the point of a total cost.
const decimals = 2

// wattHours is the number of watt-hours in one kWh.
const wattHours = 1000

// priceForm is the form of a price: digits, and digits after a point.
var priceForm = regexp.MustCompile(`^\d{1,9}(\.\d{1,9})?$`)

// Tariff is a price for each kWh. Build it with [NewTariff].
type Tariff struct {
	perKWh *big.Rat
}

// NewTariff returns the Tariff with the given price for each kWh: a decimal
// such as "0.25", with taxes, in the currency of the station, and "0" for free.
// It returns
// [ErrInvalidPrice] for any other text.
func NewTariff(perKWh string) (Tariff, error) {
	price, isNumber := new(big.Rat).SetString(perKWh)
	if !isNumber || !priceForm.MatchString(perKWh) {
		return Tariff{}, fmt.Errorf("%w: %q", ErrInvalidPrice, perKWh)
	}

	return Tariff{perKWh: price}, nil
}

// isFree says that no energy costs anything.
func (t Tariff) isFree() bool {
	return t.perKWh.Sign() == none
}

// of returns the cost of energy, in Wh, with two decimals.
func (t Tariff) of(energy *big.Rat) string {
	kWh := new(big.Rat).Quo(energy, new(big.Rat).SetInt64(wattHours))

	return new(big.Rat).Mul(kWh, t.perKWh).FloatString(decimals)
}
