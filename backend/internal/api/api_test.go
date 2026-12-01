package api_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"stockflow/internal/store"
)

func TestOrderInsufficientStock(t *testing.T) {
	reset(t)
	addProduct(t, "AAA", 1000, 50)
	addProduct(t, "BBB", 2000, 3)

	var e errBody
	do(t, "POST", "/api/orders", order("Toko", item{"AAA", 10}, item{"BBB", 5}), 409, &e)

	if e.Error.Code != "INSUFFICIENT_STOCK" || e.Error.SKU != "BBB" || e.Error.Available == nil || *e.Error.Available != 3 {
		t.Fatalf("bad error body: %+v", e)
	}
	if stock(t, "AAA") != 50 || stock(t, "BBB") != 3 {
		t.Fatal("stock changed")
	}
	if n := count(t, `SELECT (SELECT count(*) FROM sales_orders) + (SELECT count(*) FROM sales_order_items) + (SELECT count(*) FROM stock_movements)`); n != 0 {
		t.Fatalf("%d rows written", n)
	}
}

func TestOrderHappyPath(t *testing.T) {
	reset(t)
	addProduct(t, "AAA", 12500, 20)
	addProduct(t, "BBB", 3000, 10)

	var o store.Order
	do(t, "POST", "/api/orders", order("Toko", item{"BBB", 4}, item{"AAA", 2}), 201, &o)

	if o.Total != 4*3000+2*12500 {
		t.Errorf("total = %d", o.Total)
	}
	if stock(t, "AAA") != 18 || stock(t, "BBB") != 6 {
		t.Errorf("stock = %d, %d", stock(t, "AAA"), stock(t, "BBB"))
	}
	if n := count(t, `SELECT count(*) FROM stock_movements WHERE type = 'out' AND order_id = $1`, o.ID); n != 2 {
		t.Errorf("movements = %d", n)
	}
}

func TestOrderValidation(t *testing.T) {
	reset(t)
	addProduct(t, "AAA", 1000, 50)

	bodies := []any{
		order("Toko"),
		order("", item{"AAA", 1}),
		order("Toko", item{"AAA", 0}),
		order("Toko", item{"AAA", 1}, item{"AAA", 2}),
		order("Toko", item{"NOPE", 1}),
		`{"customer":"Toko","items":[{"sku":"AAA","qty":1,"unit_price":1}]}`,
	}
	for i, b := range bodies {
		status, data, err := send("POST", "/api/orders", b)
		if err != nil {
			t.Fatal(err)
		}
		if status != 400 {
			t.Errorf("case %d: got %d: %s", i, status, data)
		}
	}
	if count(t, `SELECT count(*) FROM sales_orders`) != 0 || stock(t, "AAA") != 50 {
		t.Fatal("invalid order wrote data")
	}
}

func TestAdjustStock(t *testing.T) {
	reset(t)
	id := addProduct(t, "AAA", 1000, 4)
	path := fmt.Sprintf("/api/products/%d/stock", id)

	var e errBody
	do(t, "POST", path, map[string]any{"type": "out", "qty": 5}, 409, &e)
	if e.Error.Available == nil || *e.Error.Available != 4 {
		t.Fatalf("bad error body: %+v", e)
	}
	if count(t, `SELECT count(*) FROM stock_movements`) != 0 {
		t.Fatal("movement written on 409")
	}

	do(t, "POST", path, map[string]any{"type": "in", "qty": 10, "note": "restock"}, 201, nil)
	do(t, "POST", path, map[string]any{"type": "out", "qty": 3}, 201, nil)
	if stock(t, "AAA") != 11 {
		t.Errorf("stock = %d", stock(t, "AAA"))
	}
	if count(t, `SELECT count(*) FROM stock_movements WHERE product_id = $1`, id) != 2 {
		t.Error("expected 2 movements")
	}
}

func TestCancelOrder(t *testing.T) {
	reset(t)
	addProduct(t, "AAA", 1000, 10)

	var o store.Order
	do(t, "POST", "/api/orders", order("Toko", item{"AAA", 7}), 201, &o)
	do(t, "POST", fmt.Sprintf("/api/orders/%d/cancel", o.ID), nil, 200, nil)
	do(t, "POST", fmt.Sprintf("/api/orders/%d/cancel", o.ID), nil, 409, nil)

	if stock(t, "AAA") != 10 {
		t.Errorf("stock = %d", stock(t, "AAA"))
	}
}

func TestDeleteProductWithHistory(t *testing.T) {
	reset(t)
	id := addProduct(t, "AAA", 1000, 0)
	do(t, "POST", fmt.Sprintf("/api/products/%d/stock", id), map[string]any{"type": "in", "qty": 1}, 201, nil)
	do(t, "DELETE", fmt.Sprintf("/api/products/%d", id), nil, 409, nil)
}

func TestConcurrentOrders(t *testing.T) {
	reset(t)
	addProduct(t, "HOT", 5000, 10)
	addProduct(t, "SIDE", 1000, 1000)

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		results = map[int]int{}
	)
	for i := 0; i < 60; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, _, err := send("POST", "/api/orders", order("buyer", item{"SIDE", 1}, item{"HOT", 1}))
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			results[status]++
			mu.Unlock()
		}()
	}
	wg.Wait()

	if results[http.StatusCreated] != 10 || results[http.StatusConflict] != 50 {
		t.Fatalf("results = %v", results)
	}
	if stock(t, "HOT") != 0 || stock(t, "SIDE") != 990 {
		t.Errorf("stock HOT=%d SIDE=%d", stock(t, "HOT"), stock(t, "SIDE"))
	}
}
