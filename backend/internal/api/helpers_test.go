package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow/internal/api"
	"stockflow/internal/store"
	"stockflow/migrations"
)

const defaultTestDSN = "postgres://stockflow:stockflow@localhost:5432/stockflow_test?sslmode=disable&pool_max_conns=20"

var (
	pool   *pgxpool.Pool
	server *httptest.Server
)

func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = defaultTestDSN
	}
	var err error
	pool, err = pgxpool.New(context.Background(), dsn)
	if err == nil {
		err = pool.Ping(context.Background())
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot reach test database (%v)\nstart it with `docker compose up -d db` or set TEST_DATABASE_URL\n", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server = httptest.NewServer(api.NewRouter(store.New(pool), logger))

	code := m.Run()
	server.Close()
	pool.Close()
	os.Exit(code)
}

func resetDB(t *testing.T) {
	t.Helper()
	_, err := pool.Exec(context.Background(), "DROP SCHEMA public CASCADE; CREATE SCHEMA public;\n"+migrations.Schema)
	if err != nil {
		t.Fatalf("reset schema: %v", err)
	}
}

func insertProduct(t *testing.T, sku string, price, stock int) int {
	t.Helper()
	var id int
	err := pool.QueryRow(context.Background(),
		`INSERT INTO products (sku, name, price, stock) VALUES ($1, $2, $3, $4) RETURNING id`,
		sku, "Product "+sku, price, stock).Scan(&id)
	if err != nil {
		t.Fatalf("insert product: %v", err)
	}
	return id
}

func queryInt(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return n
}

func stockOf(t *testing.T, sku string) int {
	t.Helper()
	return queryInt(t, `SELECT stock FROM products WHERE sku = $1`, sku)
}

type rowCounts struct {
	orders, items, movements int
}

func countRows(t *testing.T) rowCounts {
	t.Helper()
	return rowCounts{
		orders:    queryInt(t, `SELECT count(*) FROM sales_orders`),
		items:     queryInt(t, `SELECT count(*) FROM sales_order_items`),
		movements: queryInt(t, `SELECT count(*) FROM stock_movements`),
	}
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (r response) decode(t *testing.T, dst any) {
	t.Helper()
	if err := json.Unmarshal(r.body, dst); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

type apiError struct {
	Error struct {
		Code      string             `json:"code"`
		Message   string             `json:"message"`
		SKU       string             `json:"sku"`
		Available *int               `json:"available"`
		Details   []store.FieldError `json:"details"`
	} `json:"error"`
}

func (r response) apiError(t *testing.T) apiError {
	t.Helper()
	var e apiError
	r.decode(t, &e)
	return e
}

// call is safe to use from multiple goroutines; it reports failures through
// the returned error instead of t.Fatal.
func call(method, path string, body any, headers map[string]string) (response, error) {
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = bytes.NewBufferString(b)
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			return response{}, err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequest(method, server.URL+path, reader)
	if err != nil {
		return response{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return response{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return response{}, err
	}
	return response{status: res.StatusCode, header: res.Header, body: data}, nil
}

func mustCall(t *testing.T, method, path string, body any) response {
	t.Helper()
	res, err := call(method, path, body, nil)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return res
}

func expectStatus(t *testing.T, res response, want int) {
	t.Helper()
	if res.status != want {
		t.Fatalf("status = %d, want %d; body: %s", res.status, want, res.body)
	}
}

type orderItem struct {
	SKU string `json:"sku"`
	Qty int    `json:"qty"`
}

func orderBody(customer string, items ...orderItem) map[string]any {
	return map[string]any{"customer": customer, "items": items}
}

func execSQL(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}
