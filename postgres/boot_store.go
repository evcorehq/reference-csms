package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/evcorehq/reference-csms/boot"
	"github.com/evcorehq/reference-csms/postgres/gen"
)

// BootStore is the [boot.Store] on the table boot_answer. Build it with
// [NewBootStore]. It is safe for concurrent use.
type BootStore struct {
	queries *gen.Queries
}

var _ boot.Store = (*BootStore)(nil)

// NewBootStore returns a BootStore on conn. Run [Migrate] on the database
// first.
func NewBootStore(conn *sql.DB) *BootStore {
	return &BootStore{queries: gen.New(conn)}
}

// Get implements [boot.Store].
func (s *BootStore) Get(
	ctx context.Context,
	stationID string,
) (boot.Answer, error) {
	row, err := s.queries.GetBootAnswer(ctx, stationID)
	if errors.Is(err, sql.ErrNoRows) {
		return boot.Default(), nil
	}

	if err != nil {
		return boot.Answer{}, fmt.Errorf("postgres: get boot answer: %w", err)
	}

	answer, err := boot.NewAnswer(row.Status, row.IntervalSeconds)
	if err != nil {
		return boot.Answer{}, fmt.Errorf("postgres: boot answer row: %w", err)
	}

	return answer, nil
}

// Put implements [boot.Store].
func (s *BootStore) Put(
	ctx context.Context,
	stationID string,
	answer boot.Answer,
) error {
	err := s.queries.PutBootAnswer(ctx, gen.PutBootAnswerParams{
		StationID:       stationID,
		Status:          string(answer.Status),
		IntervalSeconds: answer.Interval,
	})
	if err != nil {
		return fmt.Errorf("postgres: put boot answer: %w", err)
	}

	return nil
}
