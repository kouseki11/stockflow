package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"stockflow/internal/store"
)

func TestCreateOrderInsufficientStockWritesNothing(t *testing.T) {
	resetDB(t)
	insertProduct(t, "AAA", 1000, 50)
	insertProduct(t, "BBB", 2000, 3)
	before := countRows(t)

	res := mustCall(t, http.MethodPost, "/api/orders",
		orderBody("Toko A", orderItem{"AAA", 10}, orderItem{"BBB", 5}))

	expectStatus(t, res, http.StatusConflict)
	e := res.apiError(t)
	if e.Error.Code != "INSUFFICIENT_STOCK" || e.Error.SKU != "BBB" || e.Error.Available == nil || *e.Error.Available != 3 {
		t.Fatalf("unexpected error body: %s", res.body)
	}
	// AAA sorts first, so its decrement already ran inside the transaction
	// before BBB failed; it must have been rolled back.
	if got := stockOf(t, "AAA"); got != 50 {
		t.Errorf("AAA stock = %d, want 50", got)
	}
	if got := stockOf(t, "BBB"); got != 3 {
		t.Errorf("BBB stock = %d, want 3", got)
	}
	if after := countRows(t); after != before {
		t.Errorf("rows changed: before %+v, after %+v", before, after)
	}
}

func TestCreateOrderHappyPath(t *testing.T) {
	resetDB(t)
	aaa := insertProduct(t, "AAA", 12500, 20)
	insertProduct(t, "BBB", 3000, 10)

	res := mustCall(t, http.MethodPost, "/api/orders",
		orderBody("  Toko B  ", orderItem{"BBB", 4}, orderItem{"AAA", 2}))
	expectStatus(t, res, http.StatusCreated)

	var order store.Order
	res.decode(t, &order)
	if order.Customer != "Toko B" || order.Status != store.OrderCreated {
		t.Errorf("customer/status = %q/%q", order.Customer, order.Status)
	}
	if want := 4*3000 + 2*12500; order.Total != want {
		t.Errorf("total = %d, want %d", order.Total, want)
	}
	if len(order.Items) != 2 || order.Items[0].SKU != "BBB" || order.Items[0].UnitPrice != 3000 || order.Items[1].UnitPrice != 12500 {
		t.Errorf("items = %+v", order.Items)
	}

	if got := stockOf(t, "AAA"); got != 18 {
		t.Errorf("AAA stock = %d, want 18", got)
	}
	if got := stockOf(t, "BBB"); got != 6 {
		t.Errorf("BBB stock = %d, want 6", got)
	}
	movements := queryInt(t,
		`SELECT count(*) FROM stock_movements WHERE type = 'out' AND order_id = $1`, order.ID)
	if movements != 2 {
		t.Errorf("out movements for order = %d, want 2", movements)
	}
	if qty := queryInt(t, `SELECT qty FROM stock_movements WHERE product_id = $1`, aaa); qty != 2 {
		t.Errorf("AAA movement qty = %d, want 2", qty)
	}
}

func TestCreateOrderValidationWritesNothing(t *testing.T) {
	resetDB(t)
	insertProduct(t, "AAA", 1000, 50)
	inactive := insertProduct(t, "OLD", 1000, 50)
	execSQL(t, `UPDATE products SET is_active = FALSE WHERE id = $1`, inactive)

	cases := []struct {
		name      string
		body      any
		wantField string
	}{
		{"empty items", orderBody("Toko"), "items"},
		{"missing customer", orderBody(" ", orderItem{"AAA", 1}), "customer"},
		{"zero qty", orderBody("Toko", orderItem{"AAA", 0}), "items[0].qty"},
		{"negative qty", orderBody("Toko", orderItem{"AAA", -3}), "items[0].qty"},
		{"duplicate sku", orderBody("Toko", orderItem{"AAA", 1}, orderItem{"AAA", 2}), "items[1].sku"},
		{"unknown sku", orderBody("Toko", orderItem{"AAA", 1}, orderItem{"NOPE", 1}), "items[1].sku"},
		{"inactive product", orderBody("Toko", orderItem{"OLD", 1}), "items[0].sku"},
		{"fractional qty", `{"customer":"Toko","items":[{"sku":"AAA","qty":1.5}]}`, "items.qty"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := countRows(t)
			res := mustCall(t, http.MethodPost, "/api/orders", tc.body)
			expectStatus(t, res, http.StatusBadRequest)
			e := res.apiError(t)
			found := false
			for _, d := range e.Error.Details {
				if d.Field == tc.wantField {
					found = true
				}
			}
			if !found {
				t.Errorf("no detail for %q in %s", tc.wantField, res.body)
			}
			if after := countRows(t); after != before {
				t.Errorf("rows changed: before %+v, after %+v", before, after)
			}
			if got := stockOf(t, "AAA"); got != 50 {
				t.Errorf("AAA stock = %d, want 50", got)
			}
		})
	}
}

func TestCreateOrderRejectsClientPrices(t *testing.T) {
	resetDB(t)
	insertProduct(t, "AAA", 1000, 50)

	res := mustCall(t, http.MethodPost, "/api/orders",
		`{"customer":"Toko","items":[{"sku":"AAA","qty":1,"unit_price":1}]}`)
	expectStatus(t, res, http.StatusBadRequest)
	if !strings.Contains(res.apiError(t).Error.Message, "unit_price") {
		t.Errorf("message should mention unit_price: %s", res.body)
	}
	if n := countRows(t).orders; n != 0 {
		t.Errorf("orders = %d, want 0", n)
	}
}

func TestCancelOrderRestoresStock(t *testing.T) {
	resetDB(t)
	insertProduct(t, "AAA", 1000, 10)

	res := mustCall(t, http.MethodPost, "/api/orders", orderBody("Toko", orderItem{"AAA", 7}))
	expectStatus(t, res, http.StatusCreated)
	var order store.Order
	res.decode(t, &order)

	res = mustCall(t, http.MethodPost, fmt.Sprintf("/api/orders/%d/cancel", order.ID), nil)
	expectStatus(t, res, http.StatusOK)
	var cancelled store.Order
	res.decode(t, &cancelled)
	if cancelled.Status != store.OrderCancelled || cancelled.CancelledAt == nil {
		t.Errorf("order after cancel: %+v", cancelled)
	}
	if got := stockOf(t, "AAA"); got != 10 {
		t.Errorf("stock = %d, want 10", got)
	}

	res = mustCall(t, http.MethodPost, fmt.Sprintf("/api/orders/%d/cancel", order.ID), nil)
	expectStatus(t, res, http.StatusConflict)
	if code := res.apiError(t).Error.Code; code != "ORDER_ALREADY_CANCELLED" {
		t.Errorf("code = %s", code)
	}
	if got := stockOf(t, "AAA"); got != 10 {
		t.Errorf("stock after second cancel = %d, want 10", got)
	}

	res = mustCall(t, http.MethodPost, "/api/orders/9999/cancel", nil)
	expectStatus(t, res, http.StatusNotFound)
}

func TestIdempotencyKeyPreventsDoubleOrder(t *testing.T) {
	resetDB(t)
	insertProduct(t, "AAA", 1000, 10)
	body := orderBody("Toko", orderItem{"AAA", 2})
	headers := map[string]string{"Idempotency-Key": "retry-1"}

	first, err := call(http.MethodPost, "/api/orders", body, headers)
	if err != nil {
		t.Fatal(err)
	}
	expectStatus(t, first, http.StatusCreated)
	second, err := call(http.MethodPost, "/api/orders", body, headers)
	if err != nil {
		t.Fatal(err)
	}
	expectStatus(t, second, http.StatusCreated)

	var a, b store.Order
	first.decode(t, &a)
	second.decode(t, &b)
	if a.ID != b.ID {
		t.Errorf("retry created a new order: %d vs %d", a.ID, b.ID)
	}
	if second.header.Get("Idempotent-Replayed") != "true" {
		t.Error("replayed response should carry Idempotent-Replayed header")
	}
	if got := stockOf(t, "AAA"); got != 8 {
		t.Errorf("stock = %d, want 8", got)
	}

	other, err := call(http.MethodPost, "/api/orders", orderBody("Toko", orderItem{"AAA", 3}), headers)
	if err != nil {
		t.Fatal(err)
	}
	expectStatus(t, other, http.StatusUnprocessableEntity)
}

func TestGetOrder(t *testing.T) {
	resetDB(t)
	insertProduct(t, "AAA", 1500, 10)
	res := mustCall(t, http.MethodPost, "/api/orders", orderBody("Toko", orderItem{"AAA", 3}))
	var created store.Order
	res.decode(t, &created)

	res = mustCall(t, http.MethodGet, fmt.Sprintf("/api/orders/%d", created.ID), nil)
	expectStatus(t, res, http.StatusOK)
	var got store.Order
	res.decode(t, &got)
	if got.Total != 4500 || len(got.Items) != 1 || got.Items[0].Name != "Product AAA" || got.Items[0].Subtotal != 4500 {
		t.Errorf("order = %+v", got)
	}

	expectStatus(t, mustCall(t, http.MethodGet, "/api/orders/424242", nil), http.StatusNotFound)
}
