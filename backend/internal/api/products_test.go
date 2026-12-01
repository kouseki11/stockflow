package api_test

import (
	"fmt"
	"net/http"
	"testing"

	"stockflow/internal/store"
)

type adjustResponse struct {
	Product  store.Product  `json:"product"`
	Movement store.Movement `json:"movement"`
}

func TestAdjustStockOutInsufficientWritesNothing(t *testing.T) {
	resetDB(t)
	id := insertProduct(t, "AAA", 1000, 4)

	res := mustCall(t, http.MethodPost, fmt.Sprintf("/api/products/%d/stock", id),
		map[string]any{"type": "out", "qty": 5, "note": "too many"})

	expectStatus(t, res, http.StatusConflict)
	e := res.apiError(t)
	if e.Error.Code != "INSUFFICIENT_STOCK" || e.Error.Available == nil || *e.Error.Available != 4 {
		t.Fatalf("unexpected error body: %s", res.body)
	}
	if got := stockOf(t, "AAA"); got != 4 {
		t.Errorf("stock = %d, want 4", got)
	}
	if n := countRows(t).movements; n != 0 {
		t.Errorf("movements = %d, want 0", n)
	}
}

func TestAdjustStockWritesMovementAndUpdatesStock(t *testing.T) {
	resetDB(t)
	id := insertProduct(t, "AAA", 1000, 4)
	path := fmt.Sprintf("/api/products/%d/stock", id)

	res := mustCall(t, http.MethodPost, path, map[string]any{"type": "in", "qty": 10, "note": "  restock  "})
	expectStatus(t, res, http.StatusCreated)
	var in adjustResponse
	res.decode(t, &in)
	if in.Product.Stock != 14 || in.Movement.Type != "in" || in.Movement.Qty != 10 {
		t.Errorf("in response = %+v", in)
	}
	if in.Movement.Note == nil || *in.Movement.Note != "restock" {
		t.Errorf("note = %v, want trimmed \"restock\"", in.Movement.Note)
	}
	if in.Product.LastMovementAt == nil {
		t.Error("last_movement_at should be set after a movement")
	}

	res = mustCall(t, http.MethodPost, path, map[string]any{"type": "out", "qty": 14})
	expectStatus(t, res, http.StatusCreated)
	if got := stockOf(t, "AAA"); got != 0 {
		t.Errorf("stock = %d, want 0", got)
	}

	res = mustCall(t, http.MethodGet, fmt.Sprintf("/api/products/%d/movements", id), nil)
	expectStatus(t, res, http.StatusOK)
	var history struct {
		Data []store.Movement `json:"data"`
	}
	res.decode(t, &history)
	if len(history.Data) != 2 || history.Data[0].Type != "out" || history.Data[1].Type != "in" {
		t.Errorf("history should be newest first: %+v", history.Data)
	}
}

func TestAdjustStockValidation(t *testing.T) {
	resetDB(t)
	id := insertProduct(t, "AAA", 1000, 4)
	path := fmt.Sprintf("/api/products/%d/stock", id)

	for _, body := range []any{
		map[string]any{"type": "sideways", "qty": 1},
		map[string]any{"type": "in", "qty": 0},
		map[string]any{"type": "in"},
		`{"type":"in","qty":"3"}`,
	} {
		expectStatus(t, mustCall(t, http.MethodPost, path, body), http.StatusBadRequest)
	}
	expectStatus(t, mustCall(t, http.MethodPost, "/api/products/999/stock",
		map[string]any{"type": "in", "qty": 1}), http.StatusNotFound)
	if n := countRows(t).movements; n != 0 {
		t.Errorf("movements = %d, want 0", n)
	}
}

func TestProductCRUD(t *testing.T) {
	resetDB(t)

	res := mustCall(t, http.MethodPost, "/api/products",
		map[string]any{"sku": "NEW-1", "name": "Kopi Susu", "price": 15000, "stock": 12})
	expectStatus(t, res, http.StatusCreated)
	var p store.Product
	res.decode(t, &p)
	if p.Stock != 12 || !p.IsActive || p.LastMovementAt == nil {
		t.Errorf("created product = %+v", p)
	}

	res = mustCall(t, http.MethodPost, "/api/products", map[string]any{"sku": "NEW-1", "name": "Dup", "price": 1})
	expectStatus(t, res, http.StatusConflict)
	if code := res.apiError(t).Error.Code; code != "DUPLICATE_SKU" {
		t.Errorf("code = %s", code)
	}

	res = mustCall(t, http.MethodPost, "/api/products", map[string]any{"sku": "", "price": -1})
	expectStatus(t, res, http.StatusBadRequest)
	if n := len(res.apiError(t).Error.Details); n != 3 {
		t.Errorf("want 3 field errors (sku, name, price), got %s", res.body)
	}

	res = mustCall(t, http.MethodPut, fmt.Sprintf("/api/products/%d", p.ID),
		map[string]any{"sku": "NEW-1", "name": "Kopi Susu Gula Aren", "price": 18000, "is_active": false})
	expectStatus(t, res, http.StatusOK)
	res.decode(t, &p)
	if p.Name != "Kopi Susu Gula Aren" || p.Price != 18000 || p.IsActive || p.Stock != 12 {
		t.Errorf("updated product = %+v", p)
	}

	res = mustCall(t, http.MethodPut, fmt.Sprintf("/api/products/%d", p.ID),
		map[string]any{"sku": "NEW-1", "name": "x", "price": 1, "stock": 999})
	expectStatus(t, res, http.StatusBadRequest)

	expectStatus(t, mustCall(t, http.MethodPut, "/api/products/999",
		map[string]any{"sku": "X", "name": "x", "price": 1}), http.StatusNotFound)
}

func TestDeleteProduct(t *testing.T) {
	resetDB(t)
	clean := insertProduct(t, "CLEAN", 1000, 0)
	used := insertProduct(t, "USED", 1000, 0)
	expectStatus(t, mustCall(t, http.MethodPost, fmt.Sprintf("/api/products/%d/stock", used),
		map[string]any{"type": "in", "qty": 1}), http.StatusCreated)

	expectStatus(t, mustCall(t, http.MethodDelete, fmt.Sprintf("/api/products/%d", clean), nil), http.StatusNoContent)
	expectStatus(t, mustCall(t, http.MethodDelete, fmt.Sprintf("/api/products/%d", clean), nil), http.StatusNotFound)

	res := mustCall(t, http.MethodDelete, fmt.Sprintf("/api/products/%d", used), nil)
	expectStatus(t, res, http.StatusConflict)
	if code := res.apiError(t).Error.Code; code != "PRODUCT_HAS_HISTORY" {
		t.Errorf("code = %s", code)
	}
	if n := countRows(t).movements; n != 1 {
		t.Errorf("movements = %d, want 1 (history is never deleted)", n)
	}
}

func TestListProducts(t *testing.T) {
	resetDB(t)
	insertProduct(t, "KOP-001", 1000, 50)
	insertProduct(t, "TEH-001", 1000, 5)
	off := insertProduct(t, "KOP-002", 1000, 2)
	execSQL(t, `UPDATE products SET is_active = FALSE, name = 'Kopi Lama' WHERE id = $1`, off)

	type list struct {
		Data  []store.Product `json:"data"`
		Page  int             `json:"page"`
		Limit int             `json:"limit"`
		Total int             `json:"total"`
	}
	get := func(query string) list {
		t.Helper()
		res := mustCall(t, http.MethodGet, "/api/products"+query, nil)
		expectStatus(t, res, http.StatusOK)
		var l list
		res.decode(t, &l)
		return l
	}

	if l := get("?search=kop"); l.Total != 2 {
		t.Errorf("search kop total = %d, want 2", l.Total)
	}
	if l := get("?search=KOPI%20lama"); l.Total != 1 || l.Data[0].SKU != "KOP-002" {
		t.Errorf("search by name = %+v", l)
	}
	if l := get("?search=%25"); l.Total != 0 {
		t.Errorf("%% must be matched literally, got %d results", l.Total)
	}
	if l := get("?status=low_stock"); l.Total != 1 || l.Data[0].SKU != "TEH-001" {
		t.Errorf("low_stock = %+v", l)
	}
	if l := get("?status=inactive"); l.Total != 1 {
		t.Errorf("inactive total = %d", l.Total)
	}
	l := get("?page=2&limit=2")
	if l.Total != 3 || len(l.Data) != 1 || l.Page != 2 || l.Limit != 2 {
		t.Errorf("pagination = %+v", l)
	}
	if l.Data[0].LastMovementAt != nil {
		t.Errorf("last_movement_at should be null without movements")
	}

	expectStatus(t, mustCall(t, http.MethodGet, "/api/products?limit=1000", nil), http.StatusBadRequest)
	expectStatus(t, mustCall(t, http.MethodGet, "/api/products?status=weird", nil), http.StatusBadRequest)
}
