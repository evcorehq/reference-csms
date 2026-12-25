package specjson

import (
	"errors"
	"math/big"

	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/protobuf/proto"
)

// ErrInvalidLimit is returned by [CheckLimit].
var ErrInvalidLimit = errors.New(
	"limit: needs one or more of maxCost, maxEnergy, maxTime and maxSoC, " +
		"none below zero, and maxSoC at most 100",
)

// The smallest value of each part, and the largest maxSoC, in percent.
const (
	zero   = 0
	maxSoC = 100
)

// CheckLimit returns [ErrInvalidLimit] when limit has no part, or a part out of
// its range (TransactionLimitType).
func CheckLimit(limit *types.TransactionLimitType) error {
	if limit == nil || proto.Equal(limit, new(types.TransactionLimitType)) ||
		isNegative(limit.MaxCost) || isNegative(limit.MaxEnergy) ||
		limit.GetMaxTime() < zero || limit.GetMaxSoC() < zero ||
		limit.GetMaxSoC() > maxSoC {
		return ErrInvalidLimit
	}

	return nil
}

// isNegative reports whether a decimal that is set is below zero, or is no
// decimal.
func isNegative(decimal *string) bool {
	if decimal == nil {
		return false
	}

	number, isNumber := new(big.Rat).SetString(*decimal)

	return !isNumber || number.Sign() < zero
}
