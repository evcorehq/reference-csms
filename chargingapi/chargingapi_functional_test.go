//go:build !unit && !integration

package chargingapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/charging"
	"github.com/evcorehq/reference-csms/chargingapi"
)

// sessions keeps the last settings.
type sessions struct {
	err     error
	limit   *types.TransactionLimitType
	station string
	provide bool
}

func (s *sessions) SetLimit(
	stationID string, limit *types.TransactionLimitType,
) error {
	s.station, s.limit = stationID, limit

	return s.err
}

func (s *sessions) ProvideProfiles(stationID string, provide bool) {
	s.station, s.provide = stationID, provide
}

func serve(
	t *testing.T, kept *sessions, method, target, body string,
) int {
	t.Helper()

	recorder := httptest.NewRecorder()
	chargingapi.NewHandler(kept).ServeHTTP(
		recorder, httptest.NewRequestWithContext(
			t.Context(), method, target, strings.NewReader(body),
		),
	)

	return recorder.Code
}

func TestLimit(t *testing.T) {
	t.Parallel()

	const target = "/stations/CS001/transaction-limit"

	kept := new(sessions)

	code := serve(t, kept, http.MethodPut, target,
		`{"maxEnergy":10000,"maxTime":120}`)
	if code != http.StatusNoContent || kept.station != "CS001" ||
		kept.limit.GetMaxEnergy() != "10000" ||
		kept.limit.GetMaxTime() != 120 || kept.limit.MaxCost != nil {
		t.Errorf("answer = %d, %v", code, kept)
	}

	for body, want := range map[string]int{
		`{}`:                http.StatusBadRequest,
		`null`:              http.StatusBadRequest,
		`{"maxPower":1}`:    http.StatusBadRequest,
		`{"maxEnergy":-1}`:  http.StatusBadRequest,
		`{"maxTime":-1}`:    http.StatusBadRequest,
		`{"maxCost":"ten"}`: http.StatusBadRequest,
	} {
		if code = serve(t, kept, http.MethodPut, target, body); code != want {
			t.Errorf("answer to %s = %d; want %d", body, code, want)
		}
	}

	if code = serve(t, kept, http.MethodGet, target, ""); code !=
		http.StatusMethodNotAllowed {
		t.Errorf("GET = %d; want 405", code)
	}
}

func TestLimit_NotSupported(t *testing.T) {
	t.Parallel()

	kept := &sessions{err: charging.ErrLimitNotSupported}

	code := serve(t, kept, http.MethodPut,
		"/stations/CS001/transaction-limit", `{"maxCost":10}`)
	if code != http.StatusConflict {
		t.Errorf("answer = %d; want 409", code)
	}
}

func TestProfiles(t *testing.T) {
	t.Parallel()

	const target = "/stations/CS001/charging-profiles"

	kept := &sessions{provide: true}

	code := serve(t, kept, http.MethodPut, target, `{"provide":false}`)
	if code != http.StatusNoContent || kept.provide {
		t.Errorf("answer = %d, %v; want 204 and no profiles", code, kept)
	}

	for _, body := range []string{`{}`, `{"provide":1}`} {
		if code = serve(t, kept, http.MethodPut, target, body); code !=
			http.StatusBadRequest {
			t.Errorf("answer to %s = %d; want 400", body, code)
		}
	}
}
