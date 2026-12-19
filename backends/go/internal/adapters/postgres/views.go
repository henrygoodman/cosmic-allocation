package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

// Read side: one SELECT per view, straight from the pool. No transaction, no aggregates.

func (s *Store) Products(ctx context.Context) ([]service.ProductView, error) {
	return query[service.ProductView](ctx, s, `
		SELECT p.sku,
		       COALESCE(SUM(b.available) FILTER (WHERE b.eta IS NULL), 0)::bigint,
		       COALESCE(SUM(b.available) FILTER (WHERE b.eta IS NOT NULL), 0)::bigint
		FROM products p
		LEFT JOIN (SELECT b.sku, b.eta, b.purchased_quantity - COALESCE(SUM(a.qty), 0) AS available
		           FROM batches b LEFT JOIN allocations a ON a.batch_id = b.id
		           GROUP BY b.id) b ON b.sku = p.sku
		GROUP BY p.sku ORDER BY p.sku`)
}

func (s *Store) Batches(ctx context.Context) ([]service.BatchView, error) {
	return query[service.BatchView](ctx, s, `
		SELECT b.reference, b.sku, b.purchased_quantity,
		       (b.purchased_quantity - COALESCE(SUM(a.qty), 0))::bigint,
		       to_char(b.eta, 'YYYY-MM-DD')
		FROM batches b LEFT JOIN allocations a ON a.batch_id = b.id
		GROUP BY b.id ORDER BY b.sku, b.eta NULLS FIRST, b.id`)
}

func (s *Store) Allocations(ctx context.Context) ([]service.AllocationView, error) {
	return query[service.AllocationView](ctx, s, `
		SELECT a.orderid, a.sku, a.qty, b.reference
		FROM allocations a JOIN batches b ON b.id = a.batch_id
		ORDER BY a.orderid, a.sku, b.id`)
}

func (s *Store) AllocationsForOrder(ctx context.Context, orderID string) ([]service.AllocationView, error) {
	return query[service.AllocationView](ctx, s, `
		SELECT a.orderid, a.sku, a.qty, b.reference
		FROM allocations a JOIN batches b ON b.id = a.batch_id
		WHERE a.orderid = $1
		ORDER BY a.sku, b.id`, orderID)
}

// query scans each row into a T, matching columns to struct fields by position.
func query[T any](ctx context.Context, s *Store, sql string, args ...any) ([]T, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("storage error: %w", err)
	}
	views, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	if err != nil {
		return nil, fmt.Errorf("storage error: %w", err)
	}
	return views, nil
}
