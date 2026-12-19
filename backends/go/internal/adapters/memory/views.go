package memory

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

// Read side: same results as the SQL in the postgres adapter, computed from the stored aggregates.

func (s *Store) Products(context.Context) ([]service.ProductView, error) {
	views := []service.ProductView{}
	s.eachProduct(func(p *domain.Product) {
		v := service.ProductView{SKU: p.SKU}
		for _, b := range p.Batches {
			if b.ETA == nil {
				v.InStock += b.AvailableQuantity()
			} else {
				v.Incoming += b.AvailableQuantity()
			}
		}
		views = append(views, v)
	})
	return views, nil
}

func (s *Store) Batches(context.Context) ([]service.BatchView, error) {
	views := []service.BatchView{}
	s.eachProduct(func(p *domain.Product) {
		for _, b := range p.Batches {
			v := service.BatchView{Ref: b.Reference, SKU: b.SKU, Qty: b.PurchasedQuantity(), Available: b.AvailableQuantity()}
			if b.ETA != nil {
				eta := b.ETA.Format(time.DateOnly)
				v.ETA = &eta
			}
			views = append(views, v)
		}
	})
	slices.SortStableFunc(views, func(a, b service.BatchView) int {
		return cmp.Or(cmp.Compare(a.SKU, b.SKU), cmp.Compare(etaKey(a), etaKey(b)))
	})
	return views, nil
}

// etaKey sorts in-stock batches (no ETA) first; ISO dates sort correctly as strings.
func etaKey(b service.BatchView) string {
	if b.ETA == nil {
		return ""
	}
	return *b.ETA
}

func (s *Store) Allocations(context.Context) ([]service.AllocationView, error) {
	views := []service.AllocationView{}
	s.eachProduct(func(p *domain.Product) {
		for _, b := range p.Batches {
			for _, l := range b.Allocations() {
				views = append(views, service.AllocationView{OrderID: l.OrderID, SKU: l.SKU, Qty: l.Qty, BatchRef: b.Reference})
			}
		}
	})
	slices.SortStableFunc(views, func(a, b service.AllocationView) int {
		return cmp.Or(cmp.Compare(a.OrderID, b.OrderID), cmp.Compare(a.SKU, b.SKU))
	})
	return views, nil
}

func (s *Store) AllocationsForOrder(ctx context.Context, orderID string) ([]service.AllocationView, error) {
	views, err := s.Allocations(ctx)
	return slices.DeleteFunc(views, func(v service.AllocationView) bool { return v.OrderID != orderID }), err
}

// eachProduct visits the stored products in SKU order while holding the lock.
func (s *Store) eachProduct(visit func(*domain.Product)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	skus := make([]string, 0, len(s.products))
	for sku := range s.products {
		skus = append(skus, sku)
	}
	slices.Sort(skus)
	for _, sku := range skus {
		visit(s.products[sku])
	}
}
