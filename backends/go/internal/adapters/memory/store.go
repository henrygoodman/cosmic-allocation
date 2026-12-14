// Package memory is the in-memory adapter: the book's fakes, used by unit tests and runnable with
// STORE=memory.
package memory

import (
	"context"
	"sync"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

type Store struct {
	mu       sync.Mutex
	products map[string]*domain.Product
}

func NewStore() *Store { return &Store{products: map[string]*domain.Product{}} }

type tracked struct {
	loadedVersion *int // nil for products added in this unit of work
	product       *domain.Product
}

type unitOfWork struct {
	store *Store
	seen  map[string]*tracked
}

func (s *Store) Begin(context.Context) (service.UnitOfWork, error) {
	return &unitOfWork{store: s, seen: map[string]*tracked{}}, nil
}

// The unit of work is its own repository: the repository only lives inside one unit of work.
func (u *unitOfWork) Products() service.ProductRepository { return u }

func (u *unitOfWork) Get(_ context.Context, sku string) (*domain.Product, error) {
	if t, ok := u.seen[sku]; ok {
		return t.product, nil
	}
	u.store.mu.Lock()
	stored, ok := u.store.products[sku]
	u.store.mu.Unlock()
	if !ok {
		return nil, nil
	}
	version := stored.VersionNumber
	t := &tracked{loadedVersion: &version, product: stored.Clone()}
	u.seen[sku] = t
	return t.product, nil
}

func (u *unitOfWork) Add(p *domain.Product) {
	u.seen[p.SKU] = &tracked{product: p}
}

func (u *unitOfWork) Commit(context.Context) error {
	u.store.mu.Lock()
	defer u.store.mu.Unlock()
	// Check every product first so a conflict leaves the store untouched (all or nothing).
	for sku, t := range u.seen {
		current, exists := u.store.products[sku]
		switch {
		case t.loadedVersion == nil && exists,
			t.loadedVersion != nil && (!exists || current.VersionNumber != *t.loadedVersion):
			return &service.ConflictError{SKU: sku}
		}
	}
	for sku, t := range u.seen {
		u.store.products[sku] = t.product.Clone()
	}
	u.seen = map[string]*tracked{}
	return nil
}

func (u *unitOfWork) Rollback(context.Context) {
	u.seen = map[string]*tracked{}
}
