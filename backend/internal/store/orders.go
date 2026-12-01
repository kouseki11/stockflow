package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	OrderCreated   = "CREATED"
	OrderCancelled = "CANCELLED"
)

type OrderItemInput struct {
	SKU string `json:"sku"`
	Qty *int   `json:"qty"`
}

type OrderInput struct {
	Customer string           `json:"customer"`
	Items    []OrderItemInput `json:"items"`
}

type OrderItem struct {
	ID        int    `json:"id"`
	SKU       string `json:"sku"`
	Name      string `json:"name"`
	Qty       int    `json:"qty"`
	UnitPrice int    `json:"unit_price"`
	Subtotal  int64  `json:"subtotal"`
}

type Order struct {
	ID          int         `json:"id"`
	Customer    string      `json:"customer"`
	Status      string      `json:"status"`
	Total       int         `json:"total"`
	CreatedAt   time.Time   `json:"created_at"`
	CancelledAt *time.Time  `json:"cancelled_at"`
	Items       []OrderItem `json:"items"`
}

type OrderSummary struct {
	ID          int        `json:"id"`
	Customer    string     `json:"customer"`
	Status      string     `json:"status"`
	Total       int        `json:"total"`
	ItemCount   int        `json:"item_count"`
	CreatedAt   time.Time  `json:"created_at"`
	CancelledAt *time.Time `json:"cancelled_at"`
}

type orderLine struct {
	sku string
	qty int
}

func validateOrder(in OrderInput) (string, []orderLine, error) {
	verr := &ValidationError{}
	customer := strings.TrimSpace(in.Customer)
	if customer == "" {
		verr.add("customer", "is required")
	} else if len(customer) > 200 {
		verr.add("customer", "must be at most 200 characters")
	}
	if len(in.Items) == 0 {
		verr.add("items", "must contain at least one item")
	}

	lines := make([]orderLine, len(in.Items))
	firstSeen := make(map[string]int, len(in.Items))
	for i, it := range in.Items {
		sku := strings.TrimSpace(it.SKU)
		if sku == "" {
			verr.add(fmt.Sprintf("items[%d].sku", i), "is required")
		} else if j, dup := firstSeen[sku]; dup {
			verr.add(fmt.Sprintf("items[%d].sku", i), "duplicate sku %q (already in items[%d])", sku, j)
		} else {
			firstSeen[sku] = i
		}
		switch {
		case it.Qty == nil:
			verr.add(fmt.Sprintf("items[%d].qty", i), "is required")
		case *it.Qty <= 0:
			verr.add(fmt.Sprintf("items[%d].qty", i), "must be greater than 0")
		case *it.Qty > MaxQty:
			verr.add(fmt.Sprintf("items[%d].qty", i), "must be at most %d", MaxQty)
		default:
			lines[i].qty = *it.Qty
		}
		lines[i].sku = sku
	}
	return customer, lines, verr.orNil()
}

func requestHash(customer string, lines []orderLine) string {
	parts := make([]string, len(lines))
	for i, l := range lines {
		parts[i] = fmt.Sprintf("%s:%d", l.sku, l.qty)
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(customer + "\n" + strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

// CreateOrder validates everything, then decrements stock for every line in a
// single transaction. Each decrement is a guarded UPDATE (stock >= qty), so
// concurrent orders cannot oversell; rows are locked in sku order so two
// orders touching the same products cannot deadlock each other.
//
// With a non-empty idempotencyKey, a retry of the same request returns the
// original order (replayed = true) instead of creating a second one.
func (s *Store) CreateOrder(ctx context.Context, in OrderInput, idempotencyKey string) (order Order, replayed bool, err error) {
	customer, lines, err := validateOrder(in)
	if err != nil {
		return Order{}, false, err
	}

	var orderID int
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if idempotencyKey != "" {
			hash := requestHash(customer, lines)
			tag, err := tx.Exec(ctx,
				`INSERT INTO idempotency_keys (key, request_hash) VALUES ($1, $2) ON CONFLICT (key) DO NOTHING`,
				idempotencyKey, hash)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				var storedHash string
				var storedOrder *int
				err := tx.QueryRow(ctx,
					`SELECT request_hash, order_id FROM idempotency_keys WHERE key = $1`, idempotencyKey,
				).Scan(&storedHash, &storedOrder)
				if err != nil {
					return err
				}
				if storedHash != hash || storedOrder == nil {
					return ErrIdempotencyKeyReused
				}
				orderID, replayed = *storedOrder, true
				return nil
			}
		}

		if err := checkProductsOrderable(ctx, tx, lines); err != nil {
			return err
		}

		type priced struct {
			productID int
			price     int
		}
		prices := make([]priced, len(lines))
		byLockOrder := make([]int, len(lines))
		for i := range byLockOrder {
			byLockOrder[i] = i
		}
		sort.Slice(byLockOrder, func(a, b int) bool { return lines[byLockOrder[a]].sku < lines[byLockOrder[b]].sku })

		var total int64
		for _, i := range byLockOrder {
			l := lines[i]
			err := tx.QueryRow(ctx,
				`UPDATE products SET stock = stock - $1 WHERE sku = $2 AND stock >= $1 RETURNING id, price`,
				l.qty, l.sku,
			).Scan(&prices[i].productID, &prices[i].price)
			if errors.Is(err, pgx.ErrNoRows) {
				var available int
				if err := tx.QueryRow(ctx, `SELECT stock FROM products WHERE sku = $1`, l.sku).Scan(&available); err != nil {
					return err
				}
				return &InsufficientStockError{SKU: l.sku, Requested: l.qty, Available: available}
			}
			if err != nil {
				return err
			}
			total += int64(l.qty) * int64(prices[i].price)
		}
		if total > maxInt32 {
			verr := &ValidationError{}
			verr.add("items", "order total exceeds the maximum of %d", maxInt32)
			return verr
		}

		if err := tx.QueryRow(ctx,
			`INSERT INTO sales_orders (customer, total) VALUES ($1, $2) RETURNING id`, customer, total,
		).Scan(&orderID); err != nil {
			return err
		}

		note := fmt.Sprintf("order #%d", orderID)
		for i, l := range lines {
			if _, err := tx.Exec(ctx,
				`INSERT INTO sales_order_items (order_id, sku, qty, unit_price) VALUES ($1, $2, $3, $4)`,
				orderID, l.sku, l.qty, prices[i].price); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO stock_movements (product_id, type, qty, note, order_id) VALUES ($1, 'out', $2, $3, $4)`,
				prices[i].productID, l.qty, note, orderID); err != nil {
				return err
			}
		}

		if idempotencyKey != "" {
			if _, err := tx.Exec(ctx,
				`UPDATE idempotency_keys SET order_id = $1 WHERE key = $2`, orderID, idempotencyKey); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Order{}, false, err
	}
	order, err = s.GetOrder(ctx, orderID)
	return order, replayed, err
}

func checkProductsOrderable(ctx context.Context, tx pgx.Tx, lines []orderLine) error {
	skus := make([]string, len(lines))
	for i, l := range lines {
		skus[i] = l.sku
	}
	rows, err := tx.Query(ctx, `SELECT sku, is_active FROM products WHERE sku = ANY($1)`, skus)
	if err != nil {
		return err
	}
	active := make(map[string]bool, len(lines))
	for rows.Next() {
		var sku string
		var isActive bool
		if err := rows.Scan(&sku, &isActive); err != nil {
			rows.Close()
			return err
		}
		active[sku] = isActive
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	verr := &ValidationError{}
	for i, l := range lines {
		isActive, found := active[l.sku]
		switch {
		case !found:
			verr.add(fmt.Sprintf("items[%d].sku", i), "unknown sku %q", l.sku)
		case !isActive:
			verr.add(fmt.Sprintf("items[%d].sku", i), "product %q is inactive", l.sku)
		}
	}
	return verr.orNil()
}

func (s *Store) GetOrder(ctx context.Context, id int) (Order, error) {
	var o Order
	err := s.pool.QueryRow(ctx,
		`SELECT id, customer, status, total, created_at, cancelled_at FROM sales_orders WHERE id = $1`, id,
	).Scan(&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.sku, p.name, i.qty, i.unit_price
		FROM sales_order_items i
		JOIN products p ON p.sku = i.sku
		WHERE i.order_id = $1
		ORDER BY i.id`, id)
	if err != nil {
		return Order{}, err
	}
	defer rows.Close()

	o.Items = []OrderItem{}
	for rows.Next() {
		var it OrderItem
		if err := rows.Scan(&it.ID, &it.SKU, &it.Name, &it.Qty, &it.UnitPrice); err != nil {
			return Order{}, err
		}
		it.Subtotal = int64(it.Qty) * int64(it.UnitPrice)
		o.Items = append(o.Items, it)
	}
	return o, rows.Err()
}

func (s *Store) ListOrders(ctx context.Context, page, limit int) ([]OrderSummary, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM sales_orders`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT o.id, o.customer, o.status, o.total,
		       (SELECT count(*) FROM sales_order_items i WHERE i.order_id = o.id),
		       o.created_at, o.cancelled_at
		FROM sales_orders o
		ORDER BY o.created_at DESC, o.id DESC
		LIMIT $1 OFFSET $2`, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	orders := []OrderSummary{}
	for rows.Next() {
		var o OrderSummary
		if err := rows.Scan(&o.ID, &o.Customer, &o.Status, &o.Total, &o.ItemCount, &o.CreatedAt, &o.CancelledAt); err != nil {
			return nil, 0, err
		}
		orders = append(orders, o)
	}
	return orders, total, rows.Err()
}

// CancelOrder flips the status with a guarded UPDATE, so of two concurrent
// cancels only one restores stock; the other gets ErrOrderCancelled.
func (s *Store) CancelOrder(ctx context.Context, id int) (Order, error) {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE sales_orders SET status = $1, cancelled_at = now() WHERE id = $2 AND status = $3`,
			OrderCancelled, id, OrderCreated)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var status string
			err := tx.QueryRow(ctx, `SELECT status FROM sales_orders WHERE id = $1`, id).Scan(&status)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			return ErrOrderCancelled
		}

		rows, err := tx.Query(ctx, `
			SELECT p.id, i.qty
			FROM sales_order_items i
			JOIN products p ON p.sku = i.sku
			WHERE i.order_id = $1
			ORDER BY i.sku`, id)
		if err != nil {
			return err
		}
		type restore struct{ productID, qty int }
		var restores []restore
		for rows.Next() {
			var r restore
			if err := rows.Scan(&r.productID, &r.qty); err != nil {
				rows.Close()
				return err
			}
			restores = append(restores, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		note := fmt.Sprintf("cancel order #%d", id)
		for _, r := range restores {
			if _, err := tx.Exec(ctx, `UPDATE products SET stock = stock + $1 WHERE id = $2`, r.qty, r.productID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO stock_movements (product_id, type, qty, note, order_id) VALUES ($1, 'in', $2, $3, $4)`,
				r.productID, r.qty, note, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return s.GetOrder(ctx, id)
}
