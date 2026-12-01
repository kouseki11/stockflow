package api_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"stockflow/internal/store"
)

// runConcurrently fires n requests at once (released together by a barrier)
// and tallies the status codes.
func runConcurrently(t *testing.T, n int, req func(i int) (response, error)) map[int]int {
	t.Helper()
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		start   = make(chan struct{})
		counts  = map[int]int{}
		callErr error
	)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			res, err := req(i)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				callErr = err
				return
			}
			counts[res.status]++
		}(i)
	}
	close(start)
	wg.Wait()
	if callErr != nil {
		t.Fatalf("request failed: %v", callErr)
	}
	return counts
}

func TestConcurrentOrdersNeverOversell(t *testing.T) {
	resetDB(t)
	insertProduct(t, "HOT", 5000, 10)
	insertProduct(t, "SIDE", 1000, 1000)

	counts := runConcurrently(t, 60, func(i int) (response, error) {
		return call(http.MethodPost, "/api/orders",
			orderBody(fmt.Sprintf("buyer-%d", i), orderItem{"SIDE", 1}, orderItem{"HOT", 1}), nil)
	})

	if counts[http.StatusCreated] != 10 || counts[http.StatusConflict] != 50 || len(counts) != 2 {
		t.Fatalf("status counts = %v, want 10x201 and 50x409", counts)
	}
	if got := stockOf(t, "HOT"); got != 0 {
		t.Errorf("HOT stock = %d, want 0", got)
	}
	// Rejected orders must not have consumed SIDE either.
	if got := stockOf(t, "SIDE"); got != 990 {
		t.Errorf("SIDE stock = %d, want 990", got)
	}
	if n := countRows(t).orders; n != 10 {
		t.Errorf("orders = %d, want 10", n)
	}
	out := queryInt(t, `SELECT COALESCE(sum(qty), 0) FROM stock_movements m JOIN products p ON p.id = m.product_id WHERE p.sku = 'HOT' AND m.type = 'out'`)
	if out != 10 {
		t.Errorf("HOT out movements = %d, want 10", out)
	}
}

func TestConcurrentOrdersWithOppositeItemOrderDoNotDeadlock(t *testing.T) {
	resetDB(t)
	insertProduct(t, "AAA", 1000, 1000)
	insertProduct(t, "BBB", 1000, 1000)

	counts := runConcurrently(t, 40, func(i int) (response, error) {
		items := []orderItem{{"AAA", 1}, {"BBB", 1}}
		if i%2 == 1 {
			items[0], items[1] = items[1], items[0]
		}
		return call(http.MethodPost, "/api/orders", orderBody("buyer", items...), nil)
	})

	if counts[http.StatusCreated] != 40 {
		t.Fatalf("status counts = %v, want 40x201", counts)
	}
	if got := stockOf(t, "AAA"); got != 960 {
		t.Errorf("AAA stock = %d, want 960", got)
	}
	if got := stockOf(t, "BBB"); got != 960 {
		t.Errorf("BBB stock = %d, want 960", got)
	}
}

func TestConcurrentStockOutNeverGoesNegative(t *testing.T) {
	resetDB(t)
	id := insertProduct(t, "AAA", 1000, 7)
	path := fmt.Sprintf("/api/products/%d/stock", id)

	counts := runConcurrently(t, 30, func(int) (response, error) {
		return call(http.MethodPost, path, map[string]any{"type": "out", "qty": 1}, nil)
	})

	if counts[http.StatusCreated] != 7 || counts[http.StatusConflict] != 23 {
		t.Fatalf("status counts = %v, want 7x201 and 23x409", counts)
	}
	if got := stockOf(t, "AAA"); got != 0 {
		t.Errorf("stock = %d, want 0", got)
	}
	if n := countRows(t).movements; n != 7 {
		t.Errorf("movements = %d, want 7", n)
	}
}

func TestConcurrentCancelRestoresStockOnce(t *testing.T) {
	resetDB(t)
	insertProduct(t, "AAA", 1000, 10)
	res := mustCall(t, http.MethodPost, "/api/orders", orderBody("Toko", orderItem{"AAA", 6}))
	expectStatus(t, res, http.StatusCreated)
	var order store.Order
	res.decode(t, &order)

	counts := runConcurrently(t, 20, func(int) (response, error) {
		return call(http.MethodPost, fmt.Sprintf("/api/orders/%d/cancel", order.ID), nil, nil)
	})

	if counts[http.StatusOK] != 1 || counts[http.StatusConflict] != 19 {
		t.Fatalf("status counts = %v, want 1x200 and 19x409", counts)
	}
	if got := stockOf(t, "AAA"); got != 10 {
		t.Errorf("stock = %d, want 10", got)
	}
}

func TestConcurrentRetriesWithSameIdempotencyKey(t *testing.T) {
	resetDB(t)
	insertProduct(t, "AAA", 1000, 100)
	headers := map[string]string{"Idempotency-Key": "double-click"}

	counts := runConcurrently(t, 15, func(int) (response, error) {
		return call(http.MethodPost, "/api/orders", orderBody("Toko", orderItem{"AAA", 5}), headers)
	})

	if counts[http.StatusCreated] != 15 {
		t.Fatalf("status counts = %v, want 15x201", counts)
	}
	if n := countRows(t).orders; n != 1 {
		t.Errorf("orders = %d, want 1", n)
	}
	if got := stockOf(t, "AAA"); got != 95 {
		t.Errorf("stock = %d, want 95", got)
	}
}
