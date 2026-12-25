package charging

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/evcorehq/ocppapi/ocpp21/command"
)

// errRejected reports a station that refused a charging profile.
var errRejected = errors.New("charging: the station rejected the profile")

// sendLater queues a charging profile for [Sessions.Run]. It drops the profile
// when too many wait: the station then uses its default profile. A nil request
// is no profile.
func (s *Sessions) sendLater(request *command.SetChargingProfileRequest) {
	if request == nil {
		return
	}

	select {
	case s.waiting <- request:
	default:
	}
}

// Run sends the charging profiles until ctx ends. It calls report after each
// one: with nil when the station accepted it, and with the reason otherwise.
// report must be safe for concurrent use. A profile goes out after the answer
// to the message that asked for it, because the engine sends nothing to a
// station while that waits for an answer.
func (s *Sessions) Run(
	ctx context.Context,
	report func(stationID string, err error),
) {
	var sending sync.WaitGroup
	defer sending.Wait()

	for {
		select {
		case <-ctx.Done():
			return
		case request := <-s.waiting:
			sending.Go(func() {
				report(request.GetStationId(), s.send(ctx, request))
			})
		}
	}
}

// send sends one charging profile.
func (s *Sessions) send(
	ctx context.Context,
	request *command.SetChargingProfileRequest,
) error {
	answer, err := command.NewCommandServiceClient(s).
		SetChargingProfile(ctx, request)
	if err != nil {
		return fmt.Errorf("charging: send profile: %w", err)
	}

	if answer.GetStatus() != profileAccepted {
		return errRejected
	}

	return nil
}
