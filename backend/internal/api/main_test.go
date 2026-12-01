package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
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

var (
	db  *pgxpool.Pool
	srv *httptest.Server
)

func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://stockflow:stockflow@localhost:5432/stockflow_test?sslmode=disable&pool_max_conns=20"
	}
	var err error
	db, err = pgxpool.New(context.Background(), dsn)
	if err == nil {
		err = db.Ping(context.Background())
	}
	if err != nil {
		log.Fatalf("test db: %v (run `docker compose up -d db`)", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv = httptest.NewServer(api.NewRouter(store.New(db), logger))

	code := m.Run()
	srv.Close()
	db.Close()
	os.Exit(code)
}

func reset(t *testing.T) {
	t.Helper()
	_, err := db.Exec(context.Background(), "DROP SCHEMA public CASCADE; CREATE SCHEMA public;\n"+migrations.Schema)
	if err != nil {
		t.Fatal(err)
	}
}

func addProduct(t *testing.T, sku string, price, stock int) int {
	t.Helper()
	var id int
	err := db.QueryRow(context.Background(),
		`INSERT INTO products (sku, name, price, stock) VALUES ($1, $1, $2, $3) RETURNING id`,
		sku, price, stock).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func stock(t *testing.T, sku string) int {
	return count(t, `SELECT stock FROM products WHERE sku = $1`, sku)
}

type errBody struct {
	Error struct {
		Code      string `json:"code"`
		SKU       string `json:"sku"`
		Available *int   `json:"available"`
	} `json:"error"`
}

func send(method, path string, body any) (int, []byte, error) {
	var r io.Reader
	if s, ok := body.(string); ok {
		r = bytes.NewBufferString(s)
	} else if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, srv.URL+path, r)
	if err != nil {
		return 0, nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	return res.StatusCode, data, err
}

func do(t *testing.T, method, path string, body any, wantStatus int, out any) {
	t.Helper()
	status, data, err := send(method, path, body)
	if err != nil {
		t.Fatal(err)
	}
	if status != wantStatus {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, status, wantStatus, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatal(err)
		}
	}
}

type item struct {
	SKU string `json:"sku"`
	Qty int    `json:"qty"`
}

func order(customer string, items ...item) map[string]any {
	return map[string]any{"customer": customer, "items": items}
}
