package api

import (
	"net/http"
	"strings"
	"time"

	"stockflow/internal/store"
)

type handler struct {
	store *store.Store
}

type page[T any] struct {
	Data  []T `json:"data"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

func (h *handler) listProducts(w http.ResponseWriter, r *http.Request) {
	p, limit, ok := pageParams(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	products, total, err := h.store.ListProducts(r.Context(), store.ProductFilter{
		Search: q.Get("search"),
		Status: q.Get("status"),
		Page:   p,
		Limit:  limit,
	})
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page[store.Product]{Data: products, Page: p, Limit: limit, Total: total})
}

func (h *handler) getProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := h.store.GetProduct(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *handler) createProduct(w http.ResponseWriter, r *http.Request) {
	var in store.ProductInput
	if !decodeJSON(w, r, &in) {
		return
	}
	p, err := h.store.CreateProduct(r.Context(), in)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (h *handler) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.ProductInput
	if !decodeJSON(w, r, &in) {
		return
	}
	p, err := h.store.UpdateProduct(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *handler) deleteProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteProduct(r.Context(), id); err != nil {
		writeStoreError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type adjustStockResponse struct {
	Product  store.Product  `json:"product"`
	Movement store.Movement `json:"movement"`
}

func (h *handler) adjustStock(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.StockAdjustment
	if !decodeJSON(w, r, &in) {
		return
	}
	p, mv, err := h.store.AdjustStock(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, adjustStockResponse{Product: p, Movement: mv})
}

func (h *handler) listMovements(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	movements, err := h.store.ListMovements(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]store.Movement{"data": movements})
}

func (h *handler) listOrders(w http.ResponseWriter, r *http.Request) {
	p, limit, ok := pageParams(w, r)
	if !ok {
		return
	}
	orders, total, err := h.store.ListOrders(r.Context(), p, limit)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page[store.OrderSummary]{Data: orders, Page: p, Limit: limit, Total: total})
}

func (h *handler) createOrder(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(key) > 255 {
		badRequest(w, "INVALID_HEADER", "Idempotency-Key must be at most 255 characters")
		return
	}
	var in store.OrderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	order, replayed, err := h.store.CreateOrder(r.Context(), in, key)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	if replayed {
		w.Header().Set("Idempotent-Replayed", "true")
	}
	writeJSON(w, http.StatusCreated, order)
}

func (h *handler) getOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	order, err := h.store.GetOrder(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *handler) cancelOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	order, err := h.store.CancelOrder(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *handler) summary(w http.ResponseWriter, r *http.Request) {
	s, err := h.store.Summary(r.Context())
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *handler) dailySales(w http.ResponseWriter, r *http.Request) {
	loc, err := time.LoadLocation(store.ReportTimeZone)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	day := time.Now().In(loc)
	if v := r.URL.Query().Get("date"); v != "" {
		day, err = time.ParseInLocation(time.DateOnly, v, loc)
		if err != nil {
			badRequest(w, "INVALID_QUERY", "date must be formatted as YYYY-MM-DD")
			return
		}
	}
	report, err := h.store.DailySales(r.Context(), day)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	if err := h.store.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, errorBody{Code: "DB_UNAVAILABLE", Message: "Database is not reachable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
