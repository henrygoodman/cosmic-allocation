// Package service is the service layer (use cases). It depends only on the domain and on the
// ports in ports.go; adapters are injected through New.
package service

import (
	"context"
	"time"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
)

type Service struct {
	uows UnitOfWorkFactory
}

func New(uows UnitOfWorkFactory) *Service { return &Service{uows: uows} }

func (s *Service) AddBatch(ctx context.Context, reference, sku string, qty int, eta *time.Time) error {
	uow, err := s.uows.Begin(ctx)
	if err != nil {
		return err
	}
	defer uow.Rollback(ctx)

	product, err := uow.Products().Get(ctx, sku)
	if err != nil {
		return err
	}
	batch := domain.NewBatch(reference, sku, qty, eta)
	if product == nil {
		uow.Products().Add(&domain.Product{SKU: sku, Batches: []*domain.Batch{batch}})
	} else {
		product.Batches = append(product.Batches, batch)
	}
	return uow.Commit(ctx)
}

func (s *Service) Allocate(ctx context.Context, orderID, sku string, qty int) (string, error) {
	uow, err := s.uows.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer uow.Rollback(ctx)

	product, err := uow.Products().Get(ctx, sku)
	if err != nil {
		return "", err
	}
	if product == nil {
		return "", &InvalidSKUError{SKU: sku}
	}
	batchRef, err := product.Allocate(domain.OrderLine{OrderID: orderID, SKU: sku, Qty: qty})
	if err != nil {
		return "", err
	}
	if err := uow.Commit(ctx); err != nil {
		return "", err
	}
	return batchRef, nil
}
