package charging

import (
	"context"
	"errors"
	"fmt"
	"sync"

	command201 "github.com/evcorehq/ocppapi/ocpp201/command"
	types201 "github.com/evcorehq/ocppapi/ocpp201/types"
	"github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/reference-csms/internal/specjson"
)

// errRejected reports a station that refused a charging profile.
var errRejected = errors.New("charging: the station rejected the profile")

// profileAccepted201 is the status Accepted of OCPP 2.0.1.
const profileAccepted201 = types201.
	ChargingProfileStatusEnumType_CHARGING_PROFILE_STATUS_ENUM_TYPE_ACCEPTED

// outgoing is a charging profile that waits to be sent.
type outgoing struct {
	request *command.SetChargingProfileRequest
	// is201 says that the station speaks OCPP 2.0.1.
	is201 bool
}

// sendLater queues the charging profile of a transaction, if it has one, for
// [Sessions.Run]. It drops the profile when too many wait: the station then
// uses its default profile.
func (s *Sessions) sendLater(running *transaction) {
	if running.profile == nil {
		return
	}

	select {
	case s.waiting <- outgoing{
		request: running.profile, is201: running.is201,
	}:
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
		case next := <-s.waiting:
			sending.Go(func() {
				report(next.request.GetStationId(), s.send(ctx, next))
			})
		}
	}
}

// send sends one charging profile.
func (s *Sessions) send(ctx context.Context, next outgoing) error {
	set := s.set
	if next.is201 {
		set = s.set201
	}

	isAccepted, err := set(ctx, next.request)
	if err != nil {
		return fmt.Errorf("charging: send profile: %w", err)
	}

	if !isAccepted {
		return errRejected
	}

	return nil
}

// set sends a charging profile to a station of OCPP 2.1, and reports whether
// the station accepted it.
func (s *Sessions) set(
	ctx context.Context,
	request *command.SetChargingProfileRequest,
) (bool, error) {
	answer, err := command.NewCommandServiceClient(s).
		SetChargingProfile(ctx, request)

	//nolint:wrapcheck // send wraps it
	return answer.GetStatus() == profileAccepted, err
}

// set201 is set for a station of OCPP 2.0.1.
func (s *Sessions) set201(
	ctx context.Context,
	request *command.SetChargingProfileRequest,
) (bool, error) {
	converted := new(command201.SetChargingProfileRequest)

	err := specjson.Convert(request, converted)
	if err != nil {
		return false, err //nolint:wrapcheck // send wraps it
	}

	answer, err := command201.NewCommandServiceClient(s).
		SetChargingProfile(ctx, converted)

	//nolint:wrapcheck // send wraps it
	return answer.GetStatus() == profileAccepted201, err
}
