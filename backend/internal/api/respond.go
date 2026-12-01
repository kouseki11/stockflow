package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"stockflow/internal/store"
)

const maxBodyBytes = 1 << 20

type errorBody struct {
	Code      string             `json:"code"`
	Message   string             `json:"message"`
	SKU       string             `json:"sku,omitempty"`
	Available *int               `json:"available,omitempty"`
	Details   []store.FieldError `json:"details,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("encode response", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, body errorBody) {
	writeJSON(w, status, map[string]errorBody{"error": body})
}

// writeStoreError maps domain errors to the HTTP error envelope. Anything it
// does not recognise is logged and returned as an opaque 500.
func writeStoreError(w http.ResponseWriter, r *http.Request, err error) {
	var (
		verr  *store.ValidationError
		stock *store.InsufficientStockError
	)
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, errorBody{
			Code:    "VALIDATION_FAILED",
			Message: summarize(verr.Fields),
			Details: verr.Fields,
		})
	case errors.As(err, &stock):
		available := stock.Available
		writeError(w, http.StatusConflict, errorBody{
			Code:      "INSUFFICIENT_STOCK",
			Message:   fmt.Sprintf("Not enough stock for %s: requested %d, available %d", stock.SKU, stock.Requested, stock.Available),
			SKU:       stock.SKU,
			Available: &available,
		})
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, errorBody{Code: "NOT_FOUND", Message: "Resource not found"})
	case errors.Is(err, store.ErrDuplicateSKU):
		writeError(w, http.StatusConflict, errorBody{
			Code:    "DUPLICATE_SKU",
			Message: "A product with this SKU already exists",
			Details: []store.FieldError{{Field: "sku", Message: "is already taken"}},
		})
	case errors.Is(err, store.ErrSKUInUse):
		writeError(w, http.StatusConflict, errorBody{
			Code:    "SKU_IN_USE",
			Message: "SKU is referenced by sales orders and cannot be changed",
			Details: []store.FieldError{{Field: "sku", Message: "is referenced by sales orders"}},
		})
	case errors.Is(err, store.ErrProductHasHistory):
		writeError(w, http.StatusConflict, errorBody{
			Code:    "PRODUCT_HAS_HISTORY",
			Message: "Product has stock movement history and cannot be deleted; deactivate it instead",
		})
	case errors.Is(err, store.ErrOrderCancelled):
		writeError(w, http.StatusConflict, errorBody{Code: "ORDER_ALREADY_CANCELLED", Message: "Order is already cancelled"})
	case errors.Is(err, store.ErrIdempotencyKeyReused):
		writeError(w, http.StatusUnprocessableEntity, errorBody{
			Code:    "IDEMPOTENCY_KEY_REUSED",
			Message: "Idempotency-Key was already used with a different request body",
		})
	default:
		slog.Error("unhandled error", "method", r.Method, "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, errorBody{Code: "INTERNAL", Message: "Internal server error"})
	}
}

func summarize(fields []store.FieldError) string {
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = f.Field + " " + f.Message
	}
	return strings.Join(parts, "; ")
}

func badRequest(w http.ResponseWriter, code, message string) {
	writeError(w, http.StatusBadRequest, errorBody{Code: code, Message: message})
}

// decodeJSON rejects unknown fields on purpose: a client sending unit_price
// or total on an order gets told so instead of having it silently ignored.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if err == nil {
		if dec.More() {
			badRequest(w, "INVALID_JSON", "Request body must contain a single JSON object")
			return false
		}
		return true
	}

	var (
		syntaxErr *json.SyntaxError
		typeErr   *json.UnmarshalTypeError
		sizeErr   *http.MaxBytesError
	)
	switch {
	case errors.Is(err, io.EOF):
		badRequest(w, "INVALID_JSON", "Request body is required")
	case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
		badRequest(w, "INVALID_JSON", "Request body is not valid JSON")
	case errors.As(err, &typeErr):
		field := typeErr.Field
		if field == "" {
			field = "body"
		}
		msg := "has the wrong type"
		switch typeErr.Type.Kind().String() {
		case "int":
			msg = "must be an integer"
		case "string":
			msg = "must be a string"
		case "bool":
			msg = "must be a boolean"
		case "slice":
			msg = "must be an array"
		}
		fe := []store.FieldError{{Field: field, Message: msg}}
		writeError(w, http.StatusBadRequest, errorBody{Code: "VALIDATION_FAILED", Message: summarize(fe), Details: fe})
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		badRequest(w, "INVALID_JSON", "Unknown field "+strings.TrimPrefix(err.Error(), "json: unknown field "))
	case errors.As(err, &sizeErr):
		writeError(w, http.StatusRequestEntityTooLarge, errorBody{Code: "BODY_TOO_LARGE", Message: "Request body is too large"})
	default:
		badRequest(w, "INVALID_JSON", "Request body could not be decoded")
	}
	return false
}

func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, errorBody{Code: "NOT_FOUND", Message: "Resource not found"})
		return 0, false
	}
	return id, true
}

// pageParams parses ?page=&limit=, defaulting to page 1 and 20 per page.
func pageParams(w http.ResponseWriter, r *http.Request) (page, limit int, ok bool) {
	page, limit = 1, 20
	q := r.URL.Query()
	if v := q.Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			badRequest(w, "INVALID_QUERY", "page must be a positive integer")
			return 0, 0, false
		}
		page = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			badRequest(w, "INVALID_QUERY", "limit must be an integer between 1 and 100")
			return 0, 0, false
		}
		limit = n
	}
	return page, limit, true
}
