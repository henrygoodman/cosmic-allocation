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
	// GetByBatchRef returns the product that owns a batch, or (nil, nil) when there is no such batch.
	GetByBatchRef(ctx context.Context, batchRef string) (*domain.Product, error)
	Add(product *domain.Product)
}

// UnitOfWork is a port: one atomic operation. Always `defer uow.Rollback(ctx)`; after a successful
// Commit, Rollback does nothing.
type UnitOfWork interface {
	Products() ProductRepository
	// Commit saves everything, then returns the events its products recorded. Because that is the only
	// way to get them, nobody can act on an event whose change was rolled back.
	Commit(ctx context.Context) ([]domain.Event, error)
	Rollback(ctx context.Context)
}

// UnitOfWorkFactory starts units of work. Every handler that changes something uses one.
type UnitOfWorkFactory interface {
	Begin(ctx context.Context) (UnitOfWork, error)
}

// Notifications is a port: tells a person about something.
type Notifications interface {
	Send(ctx context.Context, destination, message string) error
}

// Publisher is a port: tells other systems about events they may care about.
type Publisher interface {
	PublishAllocated(ctx context.Context, event domain.Allocated) error
}

// ConflictError means another unit of work changed the same product first; the caller may retry.
type ConflictError struct{ SKU string }

func (e *ConflictError) Error() string {
	return fmt.Sprintf("Concurrent update to sku %s, please retry", e.SKU)
}

type InvalidSKUError struct{ SKU string }

func (e *InvalidSKUError) Error() string { return fmt.Sprintf("Invalid sku %s", e.SKU) }

type InvalidBatchRefError struct{ Ref string }

func (e *InvalidBatchRefError) Error() string {
	return fmt.Sprintf("Invalid batch reference %s", e.Ref)
}
