# StockFlow

Inventory and sales module: products, stock adjustments and sales orders that consume stock.
Go + PostgreSQL backend, React + TypeScript frontend.

```
stockflow/
├── backend/             Go service (cmd/server, internal/api, internal/store, migrations/)
├── frontend/            React + TypeScript (Vite)
├── docker/postgres/     extra init script (creates the test database)
└── docker-compose.yml   db + backend + frontend
```

## Running it

### Everything in Docker

Requires Docker with Compose v2.

```bash
docker compose up --build
```

- UI: http://localhost:3000
- API: http://localhost:8080 (also reachable through the UI at http://localhost:3000/api)
- Postgres: `localhost:5432`, user/password/db `stockflow`

On first start Postgres runs `backend/migrations/001_schema.sql` and `002_seed.sql`
(14 products, 3 orders, one of them cancelled). These scripts only run when the data
volume is empty, so to get back to the seed state:

```bash
docker compose down -v && docker compose up --build
```

### Local development

Only the database runs in Docker:

```bash
docker compose up -d db

# terminal 1 – API on :8080
cd backend
go run ./cmd/server

# terminal 2 – UI on :5173
cd frontend
npm install
npm run dev
```

Open http://localhost:5173. Vite proxies `/api/*` to `http://localhost:8080`
(override with `API_PROXY_TARGET`), so the browser only talks to one origin and the
backend has no CORS configuration. In Docker the same role is played by nginx
(`frontend/nginx.conf`).

Backend configuration:

| Variable       | Default                                                                  |
| -------------- | ------------------------------------------------------------------------ |
| `DATABASE_URL` | `postgres://stockflow:stockflow@localhost:5432/stockflow?sslmode=disable` |
| `PORT`         | `8080`                                                                   |

## Tests

### Backend

The tests are integration tests that go through the HTTP handlers into a real
Postgres. They use the `stockflow_test` database (created by the compose init script)
and rebuild its schema before each test, so they never touch the seeded data.

```bash
docker compose up -d db
cd backend
go test -race ./...
```

Use `TEST_DATABASE_URL` to point at another database.

What is covered (`backend/internal/api/*_test.go`):

- order with one insufficient item → 409 with `sku` and `available`, no stock change and
  no order, item or movement rows, including the item whose decrement already ran
  inside the transaction
- happy path: stock decremented, `out` movements linked to the order, unit prices taken
  from the products table, server-computed total
- validation (empty items, missing customer, qty ≤ 0, fractional qty, duplicate sku,
  unknown sku, inactive product, client-supplied `unit_price`) → 400 and nothing written
- stock adjustments: insufficient `out` → 409 with nothing written; `in`/`out` write a
  movement; history is newest first
- product CRUD, delete blocked by history, list search/filter/pagination
- concurrency (run with `-race`):
  - 60 parallel orders for a SKU with 10 units → exactly 10 succeed, stock ends at 0
  - parallel orders listing the same two SKUs in opposite order → no deadlocks
  - 30 parallel stock-out requests against 7 units → exactly 7 succeed
  - 20 parallel cancels of one order → stock restored once
  - 15 parallel retries with one `Idempotency-Key` → one order

### Frontend

```bash
cd frontend
npm test
```

Vitest covers the pure logic: rupiah and relative-time formatting, form validation,
mapping server field errors (`items[1].sku`) back onto order lines, API error envelope
parsing, the API client's request building, and the `useDebounce` hook.

`npm run build` runs `tsc` in strict mode; `npm run lint` runs oxlint.

## API

All errors use one envelope:

```json
{ "error": { "code": "INSUFFICIENT_STOCK", "message": "…", "sku": "KOP-RBS-200", "available": 10 } }
```

`sku`, `available` and `details` (a list of `{field, message}`) are only present when
relevant.

| Method | Path                               | Notes |
| ------ | ---------------------------------- | ----- |
| GET    | `/api/products?search=&status=&page=&limit=` | `{data, page, limit, total}`. `search` matches sku or name, case-insensitive. `status` is optional: `active`, `inactive` or `low_stock`. `limit` defaults to 20, max 100. |
| POST   | `/api/products`                    | 201. `sku` required and unique (409 `DUPLICATE_SKU`), `name` required, `price` integer ≥ 0. Optional `stock` (recorded as an `in` movement) and `is_active`. |
| GET    | `/api/products/{id}`               | 404 when missing. |
| PUT    | `/api/products/{id}`               | Replaces `sku`, `name`, `price`; `is_active` kept if omitted. `stock` is rejected here. 404 when missing; 409 `SKU_IN_USE` when renaming a SKU that orders reference. |
| DELETE | `/api/products/{id}`               | 204; 409 `PRODUCT_HAS_HISTORY` if any movement exists. |
| POST   | `/api/products/{id}/stock`         | `{"type":"in"\|"out","qty":n,"note":"…"}` → 201 `{product, movement}`; 409 `INSUFFICIENT_STOCK` with `available`. |
| GET    | `/api/products/{id}/movements`     | `{"data":[…]}`, newest first. |
| GET    | `/api/orders?page=&limit=`         | `{data, page, limit, total}`, newest first. |
| POST   | `/api/orders`                      | `{"customer":"…","items":[{"sku":"…","qty":n}]}` → 201 with items, unit prices and total. Optional `Idempotency-Key` header. |
| GET    | `/api/orders/{id}`                 | Order, items (with product name and subtotal), status, total. |
| POST   | `/api/orders/{id}/cancel`          | Restores stock; 409 `ORDER_ALREADY_CANCELLED`. |
| GET    | `/api/reports/summary`             | Total/active products, stock value, low-stock count. |
| GET    | `/api/reports/daily-sales?date=YYYY-MM-DD` | Orders, units and revenue for one day in Asia/Jakarta (default: today). |
| GET    | `/healthz`                         | Checks the database connection. |

### curl examples

```bash
API=http://localhost:8080/api

# list / search / filter
curl "$API/products?search=kopi&page=1&limit=20"
curl "$API/products?status=low_stock"

# create, update, delete a product
curl -X POST $API/products -H 'Content-Type: application/json' \
  -d '{"sku":"GAS-LPG-3KG","name":"Gas LPG 3 kg","price":22000,"stock":40}'
curl -X PUT $API/products/15 -H 'Content-Type: application/json' \
  -d '{"sku":"GAS-LPG-3KG","name":"Gas LPG 3 kg (tabung hijau)","price":23000}'
curl -X DELETE $API/products/14          # 204 – the seeded bread has no history
curl -X DELETE $API/products/1           # 409 PRODUCT_HAS_HISTORY

# adjust stock
curl -X POST $API/products/5/stock -H 'Content-Type: application/json' \
  -d '{"type":"in","qty":24,"note":"delivery from supplier"}'
curl -X POST $API/products/8/stock -H 'Content-Type: application/json' \
  -d '{"type":"out","qty":100}'           # 409 INSUFFICIENT_STOCK, available: 6
curl $API/products/5/movements

# orders
curl -X POST $API/orders -H 'Content-Type: application/json' -H 'Idempotency-Key: 3f1c9a52' \
  -d '{"customer":"Toko Sinar Jaya","items":[{"sku":"BRS-PND-5KG","qty":2},{"sku":"GUL-PSR-1KG","qty":5}]}'
curl -X POST $API/orders -H 'Content-Type: application/json' \
  -d '{"customer":"Toko Sinar Jaya","items":[{"sku":"SUS-UHT-1L","qty":50}]}'   # 409, sku + available
curl -X POST $API/orders -H 'Content-Type: application/json' \
  -d '{"customer":"","items":[{"sku":"NOPE","qty":0}]}'                          # 400 with details
curl $API/orders/1
curl -X POST $API/orders/1/cancel

# reports
curl $API/reports/summary
curl "$API/reports/daily-sales?date=2026-12-01"
```

## Design decisions

**Stock can never go negative.** Every decrement is a single guarded statement:

```sql
UPDATE products SET stock = stock - $1 WHERE sku = $2 AND stock >= $1 RETURNING id, price
```

If no row comes back the item is short; the transaction is rolled back and the current
stock is read for the 409 body. There is no read-then-write anywhere on the stock path.
The `CHECK (stock >= 0)` constraint stays as a second line of defence.

**Orders are all-or-nothing.** Shape validation (customer, empty items, qty, duplicate
SKUs) happens before a transaction is opened. Inside the transaction, unknown and
inactive SKUs are checked before any `UPDATE` runs, then each line is decremented,
then the order, items and `out` movements are inserted. Any failure rolls everything back.

**No deadlocks between orders.** Lines are decremented in SKU order regardless of the
order in the request, so two orders touching the same products always lock rows in
the same sequence.

**Prices come from the locked row.** `unit_price` is taken from the `RETURNING` of the
decrement, i.e. from the row the transaction holds a lock on. The request decoder
rejects unknown fields, so a client that sends `unit_price` or `total` gets a 400
instead of having it silently ignored.

**Every stock change has a movement.** Manual adjustments, order lines (`out`), order
cancellations (`in`) and initial stock on product creation all write to
`stock_movements`. `stock_movements.order_id` (added to the given schema) links order
movements back to the order. `PUT /api/products/{id}` deliberately cannot change stock.

**`last_movement_at` is derived**, not stored: a correlated `max(created_at)` subquery
backed by an index on `(product_id, created_at DESC)`. It cannot drift out of sync with
the history, and at this scale the cost is negligible. If the product list grew large,
I would maintain it on the products row inside the same transactions.

**Cancellation is guarded too.** `UPDATE … SET status = 'CANCELLED' WHERE id = $1 AND
status = 'CREATED'` decides which of several concurrent cancels wins; only that one
restores stock.

**Deleting products.** A product with any movement is never deleted (409); the UI offers
"Deactivate instead". Foreign keys from movements and order items catch the race where
history appears between the check and the delete.

**Idempotency-Key.** The key and a hash of the normalised request are inserted at the
start of the order transaction with `ON CONFLICT DO NOTHING`. A concurrent retry blocks
on that row until the first transaction finishes, then returns the same order
(`Idempotent-Replayed: true`). Reusing a key with a different body is a 422. Failed
attempts (400/409) roll back the key, so the client can fix the request and retry.

**Business rules I had to choose:**
- Inactive products cannot be ordered (400 on that line).
- "Low stock" means active and `stock <= 10`; the filter and the summary card agree.
- Total stock value counts all products, active or not, since the goods are still on the shelf.
- Daily sales group orders by calendar day in Asia/Jakarta; cancelled orders are counted
  separately and excluded from revenue.
- Order lines and stock movements are limited to 1,000,000 units, and an order total
  must fit in the `INTEGER` column; both return 400 rather than a database error.

**Endpoints beyond the contract** (all additive): `GET /api/products/{id}`,
`GET /api/orders`, `GET /api/reports/summary`, the `status` query parameter on the
product list, and `/healthz`. The summary and filter are server-side because the product
list is paginated, so the browser never has the full data set.

**Migrations** are plain SQL files run by the Postgres image's init hook. That keeps
startup to one command with no extra tool, at the cost of only running on an empty
volume. The Go tests embed the same files (`backend/migrations/migrations.go`) so the
test schema cannot drift from the real one.

**Frontend.** All HTTP goes through `src/api/client.ts`, which owns URL building and turns
every non-2xx response into an `ApiError` (`code`, `sku`, `available`, `details`).
Shared types live in `src/api/types.ts`. Server state is handled with TanStack Query;
after any write that touches stock the products, orders and report queries are
invalidated, so the table, summary cards and sales card refresh together. The new-order
form keeps one idempotency key per draft and generates a new one when the draft
changes, so double clicks or retries after a network error cannot create two orders.

## What I would improve next

- A migration tool (goose or golang-migrate) instead of init scripts, so schema changes
  apply to existing databases.
- Report every short SKU in one 409 instead of the first one found.
- Expiry for idempotency keys, and returning the original status code on replay.
- Playwright tests in CI for the cross-stack flows (409 shown in the modal and on the
  order line, cancel restoring stock). I ran these flows by hand with a headless browser
  but they are not committed.
- OpenAPI spec generated from or checked against the handlers.
- Authentication and an audit field (who made each movement).
- Sorting options on the product list.

## Time spent

_Fill in your actual hours before submitting._
