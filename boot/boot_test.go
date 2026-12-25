//go:build !functional && !integration

package boot_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/internal/testutil/storetest"
)

func ExampleMemoryStore() {
	const wait = 300

	ctx := context.Background()

	var answers boot.MemoryStore

	hold, err := boot.NewAnswer("Pending", wait)
	if err != nil {
		fmt.Println(err)

		return
	}

	_ = answers.Put(ctx, "CS001", hold)

	first, _ := answers.Get(ctx, "cs001")
	other, _ := answers.Get(ctx, "CS002")

	fmt.Println(first.Status, first.Interval)
	fmt.Println(other.Status, other.Interval)
	// Output:
	// Pending 300
	// Accepted 60
}

func TestMemoryStore(t *testing.T) {
	t.Parallel()

	storetest.RunBoot(t, new(boot.MemoryStore))
}

func TestNewAnswer_Refuses(t *testing.T) {
	t.Parallel()

	const interval, negative = 60, -1

	_, err := boot.NewAnswer("accepted", interval)
	if !errors.Is(err, boot.ErrInvalidStatus) {
		t.Errorf("status: %v, want %v", err, boot.ErrInvalidStatus)
	}

	_, err = boot.NewAnswer("Accepted", negative)
	if !errors.Is(err, boot.ErrInvalidInterval) {
		t.Errorf("interval: %v, want %v", err, boot.ErrInvalidInterval)
	}
}
