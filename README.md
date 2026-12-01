# StockFlow

Small inventory + sales module. Go + PostgreSQL backend, React + TypeScript frontend.

## How to run

Everything with Docker:

```bash
docker compose up --build
```

- UI: http://localhost:3000
- API: http://localhost:8080
- Postgres: localhost:5432 (user/pass/db: `stockflow`)

Schema and seed data (14 products, 3 orders) are applied by the Postgres init scripts on
the first start. They only run on an empty volume, so to reset the data:

```bash
docker compose down -v
docker compose up --build
```

Without Docker for the apps (only the db in Docker):

```bash
docker compose up -d db

cd backend
go run ./cmd/server          # :8080

cd frontend
npm install
npm run dev                  # :5173
```

The Vite dev server proxies `/api` to `localhost:8080`, so no CORS setup is needed.
In Docker, nginx does the same thing.

Backend env vars: `DATABASE_URL` and `PORT` (defaults point to the compose db and 8080).

## Tests

Backend tests hit a real Postgres (`stockflow_test` database, created by the compose init
script). The schema is recreated before every test.

```bash
docker compose up -d db
cd backend
go test -race ./...
```

They cover: insufficient stock rejected with nothing written, happy path (stock +
movements + total), validation errors, stock adjustments, cancel restoring stock, delete
blocked by history, and 60 concurrent orders on a product with 10 units (exactly 10 must
succeed).

Frontend:

```bash
cd frontend
npm test
```

Vitest tests for formatting, form validation, error parsing in the API client and the
`useDebounce` hook.

## API

Errors always look like:

```json
{ "error": { "code": "INSUFFICIENT_STOCK", "message": "...", "sku": "KOP-RBS-200", "available": 10 } }
```

| Method | Path | Notes |
| ------ | ---- | ----- |
| GET | `/api/products?search=&status=&page=&limit=` | `status` is optional: `active`, `inactive`, `low_stock` |
| POST | `/api/products` | 201, 409 `DUPLICATE_SKU` |
| GET | `/api/products/{id}` | |
| PUT | `/api/products/{id}` | stock can't be changed here |
| DELETE | `/api/products/{id}` | 204, 409 `PRODUCT_HAS_HISTORY` |
| POST | `/api/products/{id}/stock` | 409 `INSUFFICIENT_STOCK` |
| GET | `/api/products/{id}/movements` | newest first |
| GET | `/api/orders` | |
| POST | `/api/orders` | supports `Idempotency-Key` header |
| GET | `/api/orders/{id}` | |
| POST | `/api/orders/{id}/cancel` | 409 `ORDER_ALREADY_CANCELLED` |
| GET | `/api/reports/summary` | numbers for the summary cards |
| GET | `/api/reports/daily-sales?date=YYYY-MM-DD` | Asia/Jakarta day |

Examples:

```bash
API=http://localhost:8080/api

curl "$API/products?search=kopi"
curl "$API/products?status=low_stock"

curl -X POST $API/products -H 'Content-Type: application/json' \
  -d '{"sku":"GAS-LPG-3KG","name":"Gas LPG 3 kg","price":22000,"stock":40}'
curl -X PUT $API/products/15 -H 'Content-Type: application/json' \
  -d '{"sku":"GAS-LPG-3KG","name":"Gas LPG 3 kg","price":23000}'
curl -X DELETE $API/products/14     # 204
curl -X DELETE $API/products/1      # 409, has history

curl -X POST $API/products/5/stock -H 'Content-Type: application/json' \
  -d '{"type":"in","qty":24,"note":"supplier delivery"}'
curl -X POST $API/products/8/stock -H 'Content-Type: application/json' \
  -d '{"type":"out","qty":100}'     # 409, available 6
curl $API/products/5/movements

curl -X POST $API/orders -H 'Content-Type: application/json' -H 'Idempotency-Key: abc123' \
  -d '{"customer":"Toko Sinar Jaya","items":[{"sku":"BRS-PND-5KG","qty":2},{"sku":"GUL-PSR-1KG","qty":5}]}'
curl -X POST $API/orders -H 'Content-Type: application/json' \
  -d '{"customer":"Toko Sinar Jaya","items":[{"sku":"SUS-UHT-1L","qty":50}]}'   # 409
curl $API/orders/1
curl -X POST $API/orders/1/cancel

curl $API/reports/summary
curl "$API/reports/daily-sales?date=2026-12-01"
```

## Design decisions

- Stock is decremented with `UPDATE ... SET stock = stock - $1 WHERE sku = $2 AND stock >= $1`.
  No rows back means not enough stock, the transaction is rolled back. No SELECT-then-UPDATE.
- An order is one transaction: validate first, then decrement every line, then insert the
  order, items and movements. Lines are updated in SKU order so two orders with the same
  products can't deadlock.
- `unit_price` comes from the products row in the same UPDATE. Unknown JSON fields are
  rejected, so sending `unit_price` from the client returns 400.
- Every stock change writes a movement: manual adjustments, orders, cancellations, and
  initial stock when creating a product. I added `order_id` to `stock_movements` to link
  order movements. PUT on a product can't touch stock.
- `last_movement_at` is computed from `stock_movements` (max created_at, indexed) instead of
  stored on the product, so it can't get out of sync.
- Cancel uses `UPDATE ... WHERE status = 'CREATED'`, so if two cancels race only one
  restores stock.
- Products with history can't be deleted. The UI offers to deactivate instead.
- Idempotency-Key: stored in the same transaction as the order. A retry with the same key
  returns the same order; same key with a different body returns 422.
- Inactive products can't be ordered. Low stock = active and stock <= 10.
- Extra endpoints (`GET /api/orders`, `/api/reports/summary`, `status` filter) because the
  product list is paginated, so filtering and summary numbers have to come from the server.
- Migrations are plain SQL run by the Postgres init hook. Simple, but only runs on a fresh
  volume.
- Frontend: all fetch calls are in `src/api/client.ts`, types in `src/api/types.ts`.
  TanStack Query for server state; after any stock change the product, order and report
  queries are refetched.

## What I would improve

- Proper migration tool (goose / golang-migrate).
- Return all short SKUs in the 409, not just the first one.
- Expire old idempotency keys.
- E2E tests (Playwright) in CI.
- Auth and "who did this" on movements.
- OpenAPI spec.

## Time spent

TODO
