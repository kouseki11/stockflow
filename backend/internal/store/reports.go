package store

import (
	"context"
	"time"
)

// ReportTimeZone decides which calendar day an order belongs to.
const ReportTimeZone = "Asia/Jakarta"

type Summary struct {
	TotalProducts     int   `json:"total_products"`
	ActiveProducts    int   `json:"active_products"`
	TotalStockValue   int64 `json:"total_stock_value"`
	LowStockCount     int   `json:"low_stock_count"`
	LowStockThreshold int   `json:"low_stock_threshold"`
}

func (s *Store) Summary(ctx context.Context) (Summary, error) {
	sum := Summary{LowStockThreshold: LowStockThreshold}
	err := s.pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE is_active),
		       COALESCE(sum(stock::bigint * price), 0),
		       count(*) FILTER (WHERE is_active AND stock <= $1)
		FROM products`, LowStockThreshold,
	).Scan(&sum.TotalProducts, &sum.ActiveProducts, &sum.TotalStockValue, &sum.LowStockCount)
	return sum, err
}

type DailySales struct {
	Date           string `json:"date"`
	TimeZone       string `json:"time_zone"`
	OrderCount     int    `json:"order_count"`
	CancelledCount int    `json:"cancelled_count"`
	UnitsSold      int64  `json:"units_sold"`
	Revenue        int64  `json:"revenue"`
}

// DailySales counts only orders that are still CREATED towards revenue and
// units; cancelled orders on that day are reported separately.
func (s *Store) DailySales(ctx context.Context, day time.Time) (DailySales, error) {
	out := DailySales{Date: day.Format(time.DateOnly), TimeZone: ReportTimeZone}
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE o.status = 'CREATED'),
		       count(*) FILTER (WHERE o.status = 'CANCELLED'),
		       COALESCE(sum(i.units) FILTER (WHERE o.status = 'CREATED'), 0),
		       COALESCE(sum(o.total::bigint) FILTER (WHERE o.status = 'CREATED'), 0)
		FROM sales_orders o
		CROSS JOIN LATERAL (
		    SELECT sum(qty)::bigint AS units FROM sales_order_items WHERE order_id = o.id
		) i
		WHERE (o.created_at AT TIME ZONE $1)::date = $2::date`,
		ReportTimeZone, out.Date,
	).Scan(&out.OrderCount, &out.CancelledCount, &out.UnitsSold, &out.Revenue)
	return out, err
}
