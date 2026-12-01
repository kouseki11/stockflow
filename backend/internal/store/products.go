package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type Product struct {
	ID             int        `json:"id"`
	SKU            string     `json:"sku"`
	Name           string     `json:"name"`
	Price          int        `json:"price"`
	Stock          int        `json:"stock"`
	IsActive       bool       `json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
	LastMovementAt *time.Time `json:"last_movement_at"`
}

type Movement struct {
	ID        int       `json:"id"`
	ProductID int       `json:"product_id"`
	Type      string    `json:"type"`
	Qty       int       `json:"qty"`
	Note      *string   `json:"note"`
	OrderID   *int      `json:"order_id"`
	CreatedAt time.Time `json:"created_at"`
}

// ProductInput uses pointers so "missing" and "zero" can be told apart.
type ProductInput struct {
	SKU      *string `json:"sku"`
	Name     *string `json:"name"`
	Price    *int    `json:"price"`
	Stock    *int    `json:"stock"`
	IsActive *bool   `json:"is_active"`
}

type ProductFilter struct {
	Search string
	Status string
	Page   int
	Limit  int
}

const (
	StatusActive   = "active"
	StatusInactive = "inactive"
	StatusLowStock = "low_stock"
)

// last_movement_at is derived from stock_movements instead of being stored on
// the product row; the (product_id, created_at DESC) index keeps it cheap.
const productColumns = `p.id, p.sku, p.name, p.price, p.stock, p.is_active, p.created_at,
	(SELECT max(m.created_at) FROM stock_movements m WHERE m.product_id = p.id)`

func scanProduct(row pgx.Row) (Product, error) {
	var p Product
	err := row.Scan(&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt, &p.LastMovementAt)
	return p, err
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (s *Store) ListProducts(ctx context.Context, f ProductFilter) ([]Product, int, error) {
	var (
		conds []string
		args  []any
	)
	if q := strings.TrimSpace(f.Search); q != "" {
		args = append(args, "%"+escapeLike(q)+"%")
		conds = append(conds, fmt.Sprintf("(p.sku ILIKE $%d OR p.name ILIKE $%d)", len(args), len(args)))
	}
	switch f.Status {
	case "", "all":
	case StatusActive:
		conds = append(conds, "p.is_active")
	case StatusInactive:
		conds = append(conds, "NOT p.is_active")
	case StatusLowStock:
		conds = append(conds, fmt.Sprintf("p.is_active AND p.stock <= %d", LowStockThreshold))
	default:
		verr := &ValidationError{}
		verr.add("status", "must be one of all, active, inactive, low_stock")
		return nil, 0, verr
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM products p "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.Limit, (f.Page-1)*f.Limit)
	query := fmt.Sprintf("SELECT %s FROM products p %s ORDER BY p.sku LIMIT $%d OFFSET $%d",
		productColumns, where, len(args)-1, len(args))
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	products := []Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, 0, err
		}
		products = append(products, p)
	}
	return products, total, rows.Err()
}

func (s *Store) GetProduct(ctx context.Context, id int) (Product, error) {
	p, err := scanProduct(s.pool.QueryRow(ctx, "SELECT "+productColumns+" FROM products p WHERE p.id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	return p, err
}

func validateProduct(in ProductInput, creating bool) (sku, name string, err error) {
	verr := &ValidationError{}
	if in.SKU == nil || strings.TrimSpace(*in.SKU) == "" {
		verr.add("sku", "is required")
	} else {
		sku = strings.TrimSpace(*in.SKU)
		if len(sku) > 64 {
			verr.add("sku", "must be at most 64 characters")
		}
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		verr.add("name", "is required")
	} else {
		name = strings.TrimSpace(*in.Name)
		if len(name) > 200 {
			verr.add("name", "must be at most 200 characters")
		}
	}
	switch {
	case in.Price == nil:
		verr.add("price", "is required")
	case *in.Price < 0:
		verr.add("price", "must be 0 or greater")
	case *in.Price > maxInt32:
		verr.add("price", "is too large")
	}
	if in.Stock != nil {
		switch {
		case !creating:
			verr.add("stock", "can only be changed through stock adjustments")
		case *in.Stock < 0:
			verr.add("stock", "must be 0 or greater")
		case *in.Stock > MaxQty:
			verr.add("stock", "must be at most %d", MaxQty)
		}
	}
	return sku, name, verr.orNil()
}

// CreateProduct records a non-zero initial stock as an "in" movement so the
// movement history always explains the current stock level.
func (s *Store) CreateProduct(ctx context.Context, in ProductInput) (Product, error) {
	sku, name, err := validateProduct(in, true)
	if err != nil {
		return Product{}, err
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	stock := 0
	if in.Stock != nil {
		stock = *in.Stock
	}

	var id int
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx,
			`INSERT INTO products (sku, name, price, stock, is_active) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			sku, name, *in.Price, stock, active).Scan(&id)
		if err != nil {
			return err
		}
		if stock > 0 {
			_, err = tx.Exec(ctx,
				`INSERT INTO stock_movements (product_id, type, qty, note) VALUES ($1, 'in', $2, 'initial stock')`,
				id, stock)
		}
		return err
	})
	if pgCode(err) == codeUniqueViolation {
		return Product{}, ErrDuplicateSKU
	}
	if err != nil {
		return Product{}, err
	}
	return s.GetProduct(ctx, id)
}

// UpdateProduct replaces sku, name and price. is_active is kept when omitted.
// Stock is deliberately not editable here; it only moves through AdjustStock
// and orders so that every change leaves a movement row.
func (s *Store) UpdateProduct(ctx context.Context, id int, in ProductInput) (Product, error) {
	sku, name, err := validateProduct(in, false)
	if err != nil {
		return Product{}, err
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE products SET sku = $1, name = $2, price = $3, is_active = COALESCE($4, is_active) WHERE id = $5`,
		sku, name, *in.Price, in.IsActive, id)
	switch pgCode(err) {
	case codeUniqueViolation:
		return Product{}, ErrDuplicateSKU
	case codeForeignKeyViolation:
		return Product{}, ErrSKUInUse
	}
	if err != nil {
		return Product{}, err
	}
	if tag.RowsAffected() == 0 {
		return Product{}, ErrNotFound
	}
	return s.GetProduct(ctx, id)
}

func (s *Store) DeleteProduct(ctx context.Context, id int) error {
	var exists, hasHistory bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM products WHERE id = $1),
		       EXISTS (SELECT 1 FROM stock_movements WHERE product_id = $1)`, id).Scan(&exists, &hasHistory)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	if hasHistory {
		return ErrProductHasHistory
	}
	// A movement or order line committed between the check and the delete
	// still blocks it through the foreign keys.
	tag, err := s.pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, id)
	if pgCode(err) == codeForeignKeyViolation {
		return ErrProductHasHistory
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type StockAdjustment struct {
	Type string  `json:"type"`
	Qty  *int    `json:"qty"`
	Note *string `json:"note"`
}

func validateAdjustment(in StockAdjustment) (*string, error) {
	verr := &ValidationError{}
	if in.Type != "in" && in.Type != "out" {
		verr.add("type", `must be "in" or "out"`)
	}
	switch {
	case in.Qty == nil:
		verr.add("qty", "is required")
	case *in.Qty <= 0:
		verr.add("qty", "must be greater than 0")
	case *in.Qty > MaxQty:
		verr.add("qty", "must be at most %d", MaxQty)
	}
	var note *string
	if in.Note != nil {
		if n := strings.TrimSpace(*in.Note); n != "" {
			if len(n) > 500 {
				verr.add("note", "must be at most 500 characters")
			}
			note = &n
		}
	}
	return note, verr.orNil()
}

// AdjustStock guards "out" movements inside the UPDATE itself
// (stock >= qty), so concurrent adjustments can never drive stock negative.
func (s *Store) AdjustStock(ctx context.Context, productID int, in StockAdjustment) (Product, Movement, error) {
	note, err := validateAdjustment(in)
	if err != nil {
		return Product{}, Movement{}, err
	}
	qty := *in.Qty

	var mv Movement
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var (
			query = `UPDATE products SET stock = stock + $1 WHERE id = $2 RETURNING id`
			id    int
		)
		if in.Type == "out" {
			query = `UPDATE products SET stock = stock - $1 WHERE id = $2 AND stock >= $1 RETURNING id`
		}
		err := tx.QueryRow(ctx, query, qty, productID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			var sku string
			var available int
			err := tx.QueryRow(ctx, `SELECT sku, stock FROM products WHERE id = $1`, productID).Scan(&sku, &available)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			return &InsufficientStockError{SKU: sku, Requested: qty, Available: available}
		}
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			INSERT INTO stock_movements (product_id, type, qty, note)
			VALUES ($1, $2, $3, $4)
			RETURNING id, product_id, type, qty, note, order_id, created_at`,
			productID, in.Type, qty, note,
		).Scan(&mv.ID, &mv.ProductID, &mv.Type, &mv.Qty, &mv.Note, &mv.OrderID, &mv.CreatedAt)
	})
	if err != nil {
		return Product{}, Movement{}, err
	}
	p, err := s.GetProduct(ctx, productID)
	return p, mv, err
}

func (s *Store) ListMovements(ctx context.Context, productID int) ([]Movement, error) {
	if _, err := s.GetProduct(ctx, productID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, product_id, type, qty, note, order_id, created_at
		FROM stock_movements
		WHERE product_id = $1
		ORDER BY created_at DESC, id DESC`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	movements := []Movement{}
	for rows.Next() {
		var mv Movement
		if err := rows.Scan(&mv.ID, &mv.ProductID, &mv.Type, &mv.Qty, &mv.Note, &mv.OrderID, &mv.CreatedAt); err != nil {
			return nil, err
		}
		movements = append(movements, mv)
	}
	return movements, rows.Err()
}
