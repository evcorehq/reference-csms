package paymentapi

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/reference-csms/internal/httpjson"
	"github.com/evcorehq/reference-csms/internal/specjson"
	"github.com/evcorehq/reference-csms/payment"
)

// The patterns of the routes, as [http.ServeMux] takes them.
const (
	// TerminalPath is the route of a stand-alone payment terminal.
	TerminalPath = "/stations/{id}/payments"
	// WebPath is the root of the pages behind a QR code.
	WebPath = "/pay/"
	// ReceiptPath is the root of the receipts.
	ReceiptPath = "/receipts/"
)

// maxOrders is how many web payments can wait for the driver. A new one drops
// them all when there are more: they are for a test.
const maxOrders = 1000

// Payments starts and gives the payments. A payment.Payments is one.
type Payments interface {
	Start(ctx context.Context, order payment.Order) (payment.Payment, error)
	Get(reference string) (payment.Payment, bool)
}

//go:embed pages.html
var pageText string

// page is what pages.html shows.
type page struct {
	// Title is the title and the heading.
	Title string
	// Order is the id of the order that the button authorizes, or empty.
	Order string
	// Lines holds the paragraphs.
	Lines []string
}

type handler struct {
	payments Payments
	pages    *template.Template
	orders   map[string]payment.Order
	secret   string
	guard    sync.Mutex
}

// NewHandler returns an http.Handler that serves the three routes on payments.
// secret is the shared secret of the QR codes: the Variable SharedSecret of the
// component WebPaymentsCtrlr. With an empty secret no QR code is valid. The
// handler is safe for concurrent use when payments is.
func NewHandler(payments Payments, secret string) http.Handler {
	routes := &handler{
		payments: payments,
		pages:    template.Must(template.New("page").Parse(pageText)),
		orders:   map[string]payment.Order{},
		secret:   secret,
		guard:    sync.Mutex{},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST "+TerminalPath, routes.terminal)
	mux.Handle(TerminalPath, httpjson.NotAllowed(http.MethodPost))
	mux.HandleFunc(
		"GET "+WebPath+"{station}/{evse}/{totp}/{version}", routes.scan,
	)
	mux.HandleFunc("POST "+WebPath+"{order}", routes.authorize)
	mux.HandleFunc(WebPath, routes.invalid)
	mux.HandleFunc("GET "+ReceiptPath+"{reference}", routes.receipt)

	return mux
}

// terminalBody is the body of a payment at a stand-alone terminal.
type terminalBody struct {
	CardLast4Digits string          `json:"cardLast4Digits"`
	Limit           json.RawMessage `json:"limit"`
	EVSEID          int32           `json:"evseId"`
}

// answer is the answer to the terminal.
type answer struct {
	Reference string `json:"pspRef"`
	Status    string `json:"status"`
}

func (h *handler) terminal(
	writer http.ResponseWriter,
	request *http.Request,
) {
	var body terminalBody
	if !httpjson.Read(writer, request, &body) {
		return
	}

	limit := new(types.TransactionLimitType)

	err := specjson.Read(body.Limit, limit)
	if err == nil {
		err = specjson.CheckLimit(limit)
	}

	if err != nil {
		httpjson.Error(writer, http.StatusBadRequest, err.Error())

		return
	}

	if body.EVSEID < firstEVSE {
		httpjson.Error(writer, http.StatusBadRequest,
			"body: member evseId is not above zero")

		return
	}

	// The status tells a payment that did not start its transaction.
	started, _ := h.payments.Start(request.Context(), payment.Order{
		StationID:       request.PathValue("id"),
		EVSEID:          body.EVSEID,
		CardLast4Digits: body.CardLast4Digits,
		Limit:           limit,
	})

	httpjson.Write(writer, http.StatusOK, answer{
		Reference: started.Reference, Status: string(started.Status),
	})
}

// scan shows the page of the payment for a valid QR code (C25.FR.20).
func (h *handler) scan(writer http.ResponseWriter, request *http.Request) {
	evseID, err := strconv.ParseInt(request.PathValue("evse"), decimal, idBits)
	limit, isLimit := queryLimit(request.URL.Query())
	version := request.PathValue("version")

	if err != nil || evseID < firstEVSE || !isLimit || h.secret == "" ||
		(version != "1" && version != "v1") ||
		!payment.ValidateTOTP(
			h.secret, request.PathValue("totp"), time.Now(),
		) {
		h.invalid(writer, request)

		return
	}

	orderID := h.keep(payment.Order{
		StationID:       request.PathValue("station"),
		EVSEID:          int32(evseID),
		CardLast4Digits: "",
		Limit:           limit,
	})

	h.show(writer, http.StatusOK, page{
		Title: "Pay for charging",
		Order: orderID,
		Lines: []string{
			"Charging station " + request.PathValue("station") +
				", EVSE " + request.PathValue("evse"),
			"This is a test payment. No money moves.",
		},
	})
}

// The base of the numbers in a QR code, the size of an integer of OCPP, and the
// lowest evseId.
const (
	decimal   = 10
	idBits    = 32
	firstEVSE = 1
)

// queryLimit returns the limit in the query of a QR code (C25.FR.04 to
// C25.FR.06), or nil when it has none. It returns false for an invalid one.
func queryLimit(query url.Values) (*types.TransactionLimitType, bool) {
	limit := new(types.TransactionLimitType)
	isEmpty := true

	if text := query.Get("maxenergy"); text != "" {
		limit.MaxEnergy = &text
		isEmpty = false
	}

	if text := query.Get("maxcost"); text != "" {
		limit.MaxCost = &text
		isEmpty = false
	}

	if text := query.Get("maxtime"); text != "" {
		seconds, err := strconv.ParseInt(text, decimal, idBits)
		if err != nil {
			return nil, false
		}

		short := int32(seconds)
		limit.MaxTime = &short
		isEmpty = false
	}

	if isEmpty {
		return nil, true
	}

	return limit, specjson.CheckLimit(limit) == nil
}

// keep keeps an order until the driver authorizes the payment, and returns its
// id.
func (h *handler) keep(order payment.Order) string {
	h.guard.Lock()
	defer h.guard.Unlock()

	if len(h.orders) >= maxOrders {
		clear(h.orders)
	}

	orderID := rand.Text()
	h.orders[orderID] = order

	return orderID
}

// authorize starts the transaction of an order, once.
func (h *handler) authorize(
	writer http.ResponseWriter,
	request *http.Request,
) {
	orderID := request.PathValue("order")

	h.guard.Lock()
	order, isKnown := h.orders[orderID]
	delete(h.orders, orderID)
	h.guard.Unlock()

	if !isKnown {
		h.invalid(writer, request)

		return
	}

	started, err := h.payments.Start(request.Context(), order)
	if err != nil {
		h.show(writer, http.StatusBadGateway, page{
			Title: "Charging did not start",
			Order: "",
			Lines: []string{"The payment is canceled."},
		})

		return
	}

	h.show(writer, http.StatusOK, page{
		Title: "Charging starts",
		Order: "",
		Lines: []string{"Payment reference " + started.Reference},
	})
}

// invalid shows that a QR code is not valid (C25.FR.08).
func (h *handler) invalid(writer http.ResponseWriter, _ *http.Request) {
	h.show(writer, http.StatusNotFound, page{
		Title: "This QR code is not valid",
		Order: "",
		Lines: []string{"Scan the code on the charging station again."},
	})
}

func (h *handler) receipt(writer http.ResponseWriter, request *http.Request) {
	paid, isKnown := h.payments.Get(request.PathValue("reference"))
	if !isKnown {
		h.show(writer, http.StatusNotFound, page{
			Title: "No such receipt", Order: "", Lines: nil,
		})

		return
	}

	h.show(writer, http.StatusOK, page{
		Title: "Receipt",
		Order: "",
		Lines: []string{
			"Payment reference " + paid.Reference,
			"Status " + string(paid.Status),
			"Amount " + paid.Amount,
		},
	})
}

func (h *handler) show(writer http.ResponseWriter, code int, shown page) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(code)
	// The browser may be gone; the page has nobody to report that to.
	_ = h.pages.Execute(writer, shown)
}
