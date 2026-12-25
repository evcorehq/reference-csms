//go:build !functional && !integration

package specjson_test

import (
	"errors"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/internal/specjson"
)

func TestCheckLimit(t *testing.T) {
	t.Parallel()

	amount, negative, text := "10.5", "-1", "ten"
	zero, full, over, below := int32(0), int32(100), int32(101), int32(-1)

	for _, limit := range []*types.TransactionLimitType{
		{MaxCost: &amount},
		{MaxEnergy: &amount},
		{MaxTime: &zero},
		{MaxSoC: &full},
	} {
		err := specjson.CheckLimit(limit)
		if err != nil {
			t.Errorf("CheckLimit(%v) = %v; want nil", limit, err)
		}
	}

	for _, limit := range []*types.TransactionLimitType{
		nil,
		{},
		{MaxCost: &negative},
		{MaxEnergy: &text},
		{MaxTime: &below},
		{MaxSoC: &below},
		{MaxSoC: &over},
		{MaxCost: &amount, MaxSoC: &over},
	} {
		err := specjson.CheckLimit(limit)
		if !errors.Is(err, specjson.ErrInvalidLimit) {
			t.Errorf("CheckLimit(%v) = %v; want ErrInvalidLimit", limit, err)
		}
	}
}
