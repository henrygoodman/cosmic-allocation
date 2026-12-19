// Package postgres is the Postgres adapter: hand-written SQL through pgx (a driver, not an ORM).
// One transaction per unit of work.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

type Store struct {
	pool *pgxpool.Pool
}

// Connect uses the standard libpq variables (PGHOST, PGPORT, PGUSER, PGPASSWORD, PGDATABASE).
func Connect(ctx context.Context) (*Store, error) {
	pool, err := pgxpool.New(ctx, "")
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

type tracked struct {
	loadedVersion *int
	product       *domain.Product
}

type unitOfWork struct {
	tx   pgx.Tx
	seen map[string]*tracked
}

func (s *Store) Begin(ctx context.Context) (service.UnitOfWork, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("storage error: %w", err)
	}
	return &unitOfWork{tx: tx, seen: map[string]*tracked{}}, nil
}

func (u *unitOfWork) Products() service.ProductRepository { return u }

func (u *unitOfWork) Get(ctx context.Context, sku string) (*domain.Product, error) {
	if t, ok := u.seen[sku]; ok {
		return t.product, nil
	}
	p, err := u.load(ctx, sku)
	if err != nil || p == nil {
		return nil, err
	}
	version := p.VersionNumber
	u.seen[sku] = &tracked{loadedVersion: &version, product: p}
	return p, nil
}

func (u *unitOfWork) GetByBatchRef(ctx context.Context, batchRef string) (*domain.Product, error) {
	var sku string
	err := u.tx.QueryRow(ctx, "SELECT sku FROM batches WHERE reference = $1", batchRef).Scan(&sku)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("storage error: %w", err)
	}
	return u.Get(ctx, sku)
}

func (u *unitOfWork) Add(p *domain.Product) {
	u.seen[p.SKU] = &tracked{product: p}
}

func (u *unitOfWork) load(ctx context.Context, sku string) (*domain.Product, error) {
	var version int
	err := u.tx.QueryRow(ctx, "SELECT version_number FROM products WHERE sku = $1", sku).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("storage error: %w", err)
	}

	lines := map[string][]domain.OrderLine{}
	rows, err := u.tx.Query(ctx, `SELECT b.reference, a.orderid, a.qty FROM allocations a
		JOIN batches b ON b.id = a.batch_id WHERE b.sku = $1`, sku)
	if err != nil {
		return nil, fmt.Errorf("storage error: %w", err)
	}
	for rows.Next() {
		var ref string
		l := domain.OrderLine{SKU: sku}
		if err := rows.Scan(&ref, &l.OrderID, &l.Qty); err != nil {
			return nil, fmt.Errorf("storage error: %w", err)
		}
		lines[ref] = append(lines[ref], l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage error: %w", err)
	}

	product := &domain.Product{SKU: sku, VersionNumber: version}
	rows, err = u.tx.Query(ctx, "SELECT reference, purchased_quantity, eta FROM batches WHERE sku = $1 ORDER BY id", sku)
	if err != nil {
		return nil, fmt.Errorf("storage error: %w", err)
	}
	for rows.Next() {
		var ref string
		var qty int
		var eta *time.Time
		if err := rows.Scan(&ref, &qty, &eta); err != nil {
			return nil, fmt.Errorf("storage error: %w", err)
		}
		product.Batches = append(product.Batches, domain.RestoreBatch(ref, sku, qty, eta, lines[ref]))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage error: %w", err)
	}
	return product, nil
}

func (u *unitOfWork) save(ctx context.Context, t *tracked) error {
	p := t.product
	var tag pgconn.CommandTag
	var err error
	if t.loadedVersion == nil {
		tag, err = u.tx.Exec(ctx, "INSERT INTO products (sku, version_number) VALUES ($1, $2) ON CONFLICT DO NOTHING",
			p.SKU, p.VersionNumber)
	} else {
		// Optimistic concurrency: only succeeds if nobody committed a change since we loaded it.
		tag, err = u.tx.Exec(ctx, "UPDATE products SET version_number = $2 WHERE sku = $1 AND version_number = $3",
			p.SKU, p.VersionNumber, *t.loadedVersion)
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &service.ConflictError{SKU: p.SKU}
	}

	for _, b := range p.Batches {
		var id int
		err := u.tx.QueryRow(ctx, `INSERT INTO batches (reference, sku, purchased_quantity, eta) VALUES ($1, $2, $3, $4)
			ON CONFLICT (reference) DO UPDATE SET purchased_quantity = EXCLUDED.purchased_quantity,
			eta = EXCLUDED.eta WHERE batches.sku = EXCLUDED.sku RETURNING id`,
			b.Reference, b.SKU, b.PurchasedQuantity(), b.ETA).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.DuplicateBatchError{Ref: b.Reference} // it belongs to another sku
		}
		if err != nil {
			return err
		}
		if _, err := u.tx.Exec(ctx, "DELETE FROM allocations WHERE batch_id = $1", id); err != nil {
			return err
		}
		for _, l := range b.Allocations() {
			if _, err := u.tx.Exec(ctx, "INSERT INTO allocations (batch_id, orderid, sku, qty) VALUES ($1, $2, $3, $4)",
				id, l.OrderID, l.SKU, l.Qty); err != nil {
				return err
			}
		}
	}
	return nil
}

func (u *unitOfWork) Commit(ctx context.Context) ([]domain.Event, error) {
	var events []domain.Event
	for _, t := range u.seen {
		if err := u.save(ctx, t); err != nil {
			var conflict *service.ConflictError
			var duplicate *domain.DuplicateBatchError
			var pgErr *pgconn.PgError
			switch {
			case errors.As(err, &conflict), errors.As(err, &duplicate):
				return nil, err
			case errors.As(err, &pgErr) && pgErr.Code == "23505": // unique violation: a concurrent insert won
				return nil, &service.ConflictError{SKU: t.product.SKU}
			default:
				return nil, fmt.Errorf("storage error: %w", err)
			}
		}
		events = append(events, t.product.PopEvents()...)
	}
	if err := u.tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("storage error: %w", err)
	}
	return events, nil
}

func (u *unitOfWork) Rollback(ctx context.Context) {
	_ = u.tx.Rollback(ctx) // after Commit this returns pgx.ErrTxClosed, which is fine
}
