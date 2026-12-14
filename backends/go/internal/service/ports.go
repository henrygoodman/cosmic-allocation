package service

import (
	"context"
	"fmt"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
)

// ProductRepository is a port: collection-like access to Product aggregates. Products returned by
// Get are tracked, and changes to them are saved when the owning unit of work commits.
type ProductRepository interface {
	// Get returns (nil, nil) when the sku does not exist.
	Get(ctx context.Context, sku string) (*domain.Product, error)
	Add(product *domain.Product)
}

// UnitOfWork is a port: one atomic operation. Always `defer uow.Rollback(ctx)`; after a successful
// Commit, Rollback does nothing.
type UnitOfWork interface {
	Products() ProductRepository
	Commit(ctx context.Context) error
	Rollback(ctx context.Context)
}

// UnitOfWorkFactory starts units of work. It is the one dependency the service layer receives.
type UnitOfWorkFactory interface {
	Begin(ctx context.Context) (UnitOfWork, error)
}

// ConflictError means another unit of work changed the same product first; the caller may retry.
type ConflictError struct{ SKU string }

func (e *ConflictError) Error() string {
	return fmt.Sprintf("Concurrent update to sku %s, please retry", e.SKU)
}

type InvalidSKUError struct{ SKU string }

func (e *InvalidSKUError) Error() string { return fmt.Sprintf("Invalid sku %s", e.SKU) }
