package storetest

import (
	"testing"

	"github.com/evcorehq/reference-csms/boot"
)

// RunBoot checks that store, which must be empty, keeps the rules of the
// boot.Store interface.
func RunBoot(t *testing.T, store boot.Store) {
	t.Helper()

	const station, sameStation, wait = "CS-1", "cs-1", 5

	checkAnswer(t, store, station, boot.Default())

	for _, answer := range []boot.Answer{
		{Status: boot.StatusPending, Interval: wait},
		{Status: boot.StatusRejected, Interval: wait},
	} {
		err := store.Put(t.Context(), station, answer)
		if err != nil {
			t.Fatalf("Put(%v) error = %v", answer, err)
		}

		checkAnswer(t, store, sameStation, answer)
	}

	checkAnswer(t, store, "CS-2", boot.Default())
}

func checkAnswer(
	t *testing.T,
	store boot.Store,
	station string,
	want boot.Answer,
) {
	t.Helper()

	got, err := store.Get(t.Context(), station)
	if err != nil || got != want {
		t.Errorf("Get(%s) = %v, %v; want %v", station, got, err, want)
	}
}
