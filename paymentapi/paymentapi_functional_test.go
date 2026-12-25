//go:build !unit && !integration

package paymentapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/reference-csms/payment"
	"github.com/evcorehq/reference-csms/paymentapi"
)

const (
	secret    = "mysharedsecret"
	reference = "PSP-1"
	stationID = "CS001"
	// evsePath is the start of the web page of EVSE 1.
	evsePath = "/pay/CS001/1/"
	// version1 is the end of the page: the version of the password.
	version1 = "/1"
	terminal = "/stations/CS001/payments"
)

var errStation = errors.New("station offline")

// payments keeps the orders, and fails with err.
type payments struct {
	err    error
	orders []payment.Order
}

func (p *payments) Start(
	_ context.Context, order payment.Order,
) (payment.Payment, error) {
	p.orders = append(p.orders, order)

	status := payment.Authorized
	if p.err != nil {
		status = payment.Canceled
	}

	return payment.Payment{
		Reference: reference, Amount: "", Status: status,
	}, p.err
}

func (*payments) Get(pspRef string) (payment.Payment, bool) {
	return payment.Payment{
		Reference: pspRef, Amount: "18.15", Status: payment.Settled,
	}, pspRef == reference
}

// serve sends a request to the API and returns the answer.
func serve(
	t *testing.T, handler http.Handler, method, target, body string,
) (int, string) {
	t.Helper()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(), method, target, strings.NewReader(body),
	))

	return recorder.Code, recorder.Body.String()
}

// A terminal starts a transaction with the limit of its payment (C24).
func TestTerminal(t *testing.T) {
	t.Parallel()

	kept := new(payments)
	handler := paymentapi.NewHandler(kept, secret)

	code, body := serve(t, handler, http.MethodPost, terminal,
		`{"evseId":1,"cardLast4Digits":"1234","limit":{"maxCost":50.00}}`)
	if code != http.StatusOK ||
		body != `{"pspRef":"PSP-1","status":"Authorized"}`+"\n" {
		t.Errorf("answer = %d %s", code, body)
	}

	order := kept.orders[0]
	if order.StationID != stationID || order.EVSEID != 1 ||
		order.CardLast4Digits != "1234" ||
		order.Limit.GetMaxCost() != "50.00" {
		t.Errorf("order = %v", order)
	}
}

// An invalid payment starts nothing.
func TestTerminal_Invalid(t *testing.T) {
	t.Parallel()

	kept := new(payments)
	handler := paymentapi.NewHandler(kept, secret)

	for _, invalid := range []string{
		`{`, `{"evseId":1}`, `{"evseId":0,"limit":{"maxCost":1}}`,
		`{"evseId":1,"limit":{}}`, `{"evseId":1,"limit":{"maxCost":-1}}`,
		`{"evseId":1,"limit":{"maxSoC":101}}`,
	} {
		code, _ := serve(t, handler, http.MethodPost, terminal, invalid)
		if code != http.StatusBadRequest {
			t.Errorf("answer to %s = %d; want 400", invalid, code)
		}
	}

	code, _ := serve(t, handler, http.MethodGet, terminal, "")
	if code != http.StatusMethodNotAllowed || kept.orders != nil {
		t.Errorf("GET = %d, %d orders; want 405, 0", code, len(kept.orders))
	}
}

var action = regexp.MustCompile(`action="(/pay/[A-Z0-9]+)"`)

// A valid QR code leads to the payment page (C25.FR.20), and the payment starts
// the transaction, once (C25.FR.23).
func TestScan(t *testing.T) {
	t.Parallel()

	kept := new(payments)
	handler := paymentapi.NewHandler(kept, secret)
	password := payment.TOTP(secret, time.Now())

	code, body := serve(t, handler, http.MethodGet, evsePath+password+
		"/v1?maxenergy=20000&maxtime=60&maxcost=5.5", "")

	form := action.FindStringSubmatch(body)
	if code != http.StatusOK || form == nil || len(kept.orders) != 0 {
		t.Fatalf("page = %d %s; want the form", code, body)
	}

	code, body = serve(t, handler, http.MethodPost, form[1], "")
	if code != http.StatusOK || !strings.Contains(body, reference) {
		t.Errorf("payment = %d %s", code, body)
	}

	code, _ = serve(t, handler, http.MethodPost, form[1], "")
	if code != http.StatusNotFound {
		t.Errorf("second payment = %d; want 404", code)
	}

	checkOrders(t, kept.orders)
}

// checkOrders checks that there is one order, with the limit of the QR code.
func checkOrders(t *testing.T, orders []payment.Order) {
	t.Helper()

	if len(orders) != 1 {
		t.Fatalf("%d orders; want 1", len(orders))
	}

	order := orders[0]
	if order.StationID != stationID || order.EVSEID != 1 ||
		order.Limit.GetMaxEnergy() != "20000" ||
		order.Limit.GetMaxTime() != 60 || order.Limit.GetMaxCost() != "5.5" {
		t.Errorf("order = %v", order)
	}
}

// An invalid QR code gets a page that says so, and starts nothing (C25.FR.08
// and C25.FR.09).
func TestScan_Invalid(t *testing.T) {
	t.Parallel()

	password := payment.TOTP(secret, time.Now())

	//nolint:gosec // these are paths
	for name, target := range map[string]string{
		"password":   "/pay/CS001/1/00000000/1",
		"no station": "/pay/1/" + password + version1,
		"evse":       "/pay/CS001/x/" + password + version1,
		"version":    evsePath + password + "/2",
		"time":       evsePath + password + "/1?maxtime=x",
		"energy":     evsePath + password + "/1?maxenergy=-1",
	} {
		kept := new(payments)
		code, body := serve(t, paymentapi.NewHandler(kept, secret),
			http.MethodGet, target, "")

		if code != http.StatusNotFound ||
			!strings.Contains(body, "QR code is not valid") ||
			strings.Contains(body, "<form") {
			t.Errorf("%s: page = %d %s", name, code, body)
		}
	}

	code, _ := serve(t, paymentapi.NewHandler(new(payments), ""),
		http.MethodGet, evsePath+payment.TOTP("", time.Now())+version1, "")
	if code != http.StatusNotFound {
		t.Errorf("page without a secret = %d; want 404", code)
	}
}

func TestAuthorize_Failure(t *testing.T) {
	t.Parallel()

	handler := paymentapi.NewHandler(&payments{err: errStation}, secret)
	_, body := serve(t, handler, http.MethodGet,
		evsePath+payment.TOTP(secret, time.Now())+version1, "")
	form := action.FindStringSubmatch(body)

	code, _ := serve(t, handler, http.MethodPost, form[1], "")
	if code != http.StatusBadGateway {
		t.Errorf("payment = %d; want 502", code)
	}
}

func TestReceipt(t *testing.T) {
	t.Parallel()

	handler := paymentapi.NewHandler(new(payments), secret)

	code, body := serve(t, handler, http.MethodGet, "/receipts/PSP-1", "")
	if code != http.StatusOK || !strings.Contains(body, "18.15") ||
		!strings.Contains(body, "Settled") {
		t.Errorf("receipt = %d %s", code, body)
	}

	code, _ = serve(t, handler, http.MethodGet, "/receipts/other", "")
	if code != http.StatusNotFound {
		t.Errorf("unknown receipt = %d; want 404", code)
	}
}
