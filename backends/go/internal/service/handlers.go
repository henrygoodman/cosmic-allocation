// Package service is the service layer: one handler per command or event, and the message bus that
// routes to them. It depends only on the domain and on the ports in ports.go.
package service

import (
	"context"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
)

// Handlers holds what the handlers depend on. A method value such as h.Allocate carries h with it,
// so it needs only a message: that is dependency injection without a framework (chapter 13).
type Handlers struct {
	UnitsOfWork   UnitOfWorkFactory
	Notifications Notifications
	Publisher     Publisher
}

func (h *Handlers) CreateBatch(ctx context.Context, cmd domain.CreateBatch) ([]domain.Event, error) {
	uow, err := h.UnitsOfWork.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer uow.Rollback(ctx)

	product, err := uow.Products().Get(ctx, cmd.SKU)
	if err != nil {
		return nil, err
	}
	batch := domain.NewBatch(cmd.Ref, cmd.SKU, cmd.Qty, cmd.ETA)
	if product == nil {
		uow.Products().Add(&domain.Product{SKU: cmd.SKU, Batches: []*domain.Batch{batch}})
	} else if err := product.AddBatch(batch); err != nil {
		return nil, err
	}
	return uow.Commit(ctx)
}

// Allocate succeeds even when there is no stock: that is an outcome, reported by the OutOfStock
// event. Callers who want to know which batch was chosen read it back (see Views).
func (h *Handlers) Allocate(ctx context.Context, cmd domain.Allocate) ([]domain.Event, error) {
	uow, err := h.UnitsOfWork.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer uow.Rollback(ctx)

	product, err := uow.Products().Get(ctx, cmd.SKU)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, &InvalidSKUError{SKU: cmd.SKU}
	}
	product.Allocate(domain.OrderLine{OrderID: cmd.OrderID, SKU: cmd.SKU, Qty: cmd.Qty})
	return uow.Commit(ctx)
}

func (h *Handlers) ChangeBatchQuantity(ctx context.Context, cmd domain.ChangeBatchQuantity) ([]domain.Event, error) {
	uow, err := h.UnitsOfWork.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer uow.Rollback(ctx)

	product, err := uow.Products().GetByBatchRef(ctx, cmd.Ref)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, &InvalidBatchRefError{Ref: cmd.Ref}
	}
	product.ChangeBatchQuantity(cmd.Ref, cmd.Qty)
	return uow.Commit(ctx)
}

// Reallocate finds a new batch for a line that lost its old one. It runs in its own unit of work, so
// for a moment the line is allocated nowhere: that is eventual consistency.
func (h *Handlers) Reallocate(ctx context.Context, event domain.Deallocated) ([]domain.Event, error) {
	return h.Allocate(ctx, domain.Allocate(event))
}

func (h *Handlers) SendOutOfStockNotification(ctx context.Context, event domain.OutOfStock) ([]domain.Event, error) {
	return nil, h.Notifications.Send(ctx, "stock@example.com", "Out of stock for "+event.SKU)
}

func (h *Handlers) PublishAllocated(ctx context.Context, event domain.Allocated) ([]domain.Event, error) {
	return nil, h.Publisher.PublishAllocated(ctx, event)
}
