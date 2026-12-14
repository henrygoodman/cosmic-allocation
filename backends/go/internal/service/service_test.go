// Service tests run against the in-memory adapter, the Go version of the book's FakeUnitOfWork.
package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/memory"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

var ctx = context.Background()

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestAllocateReturnsBatchRefAndPersists(t *testing.T) {
	svc := service.New(memory.NewStore())
	must(t, svc.AddBatch(ctx, "b1", "LAMP", 100, nil))
	if ref, err := svc.Allocate(ctx, "o1", "LAMP", 10); err != nil || ref != "b1" {
		t.Fatalf("got %q, %v", ref, err)
	}
	must(t, svc.AddBatch(ctx, "b2", "LAMP", 100, nil))
	if ref, err := svc.Allocate(ctx, "o2", "LAMP", 95); err != nil || ref != "b2" { // b1 has 90 left
		t.Fatalf("got %q, %v", ref, err)
	}
}

func TestInvalidSKUAndOutOfStock(t *testing.T) {
	svc := service.New(memory.NewStore())
	must(t, svc.AddBatch(ctx, "b1", "LAMP", 1, nil))
	var invalid *service.InvalidSKUError
	if _, err := svc.Allocate(ctx, "o1", "NOPE", 1); !errors.As(err, &invalid) {
		t.Fatalf("err = %v, want InvalidSKUError", err)
	}
	var oos *domain.OutOfStockError
	if _, err := svc.Allocate(ctx, "o1", "LAMP", 2); !errors.As(err, &oos) {
		t.Fatalf("err = %v, want OutOfStockError", err)
	}
}

func TestRollbackDoesNotPersist(t *testing.T) {
	store := memory.NewStore()
	svc := service.New(store)
	must(t, svc.AddBatch(ctx, "b1", "LAMP", 10, nil))

	uow, err := store.Begin(ctx)
	must(t, err)
	p, err := uow.Products().Get(ctx, "LAMP")
	must(t, err)
	_, err = p.Allocate(domain.OrderLine{OrderID: "o1", SKU: "LAMP", Qty: 10})
	must(t, err)
	uow.Rollback(ctx)

	if ref, err := svc.Allocate(ctx, "o2", "LAMP", 10); err != nil || ref != "b1" {
		t.Fatalf("got %q, %v", ref, err)
	}
}

func TestConcurrentUpdateIsAConflict(t *testing.T) {
	store := memory.NewStore()
	must(t, service.New(store).AddBatch(ctx, "b1", "LAMP", 10, nil))
	a, _ := store.Begin(ctx)
	b, _ := store.Begin(ctx)
	for i, uow := range []service.UnitOfWork{a, b} {
		p, err := uow.Products().Get(ctx, "LAMP")
		must(t, err)
		_, err = p.Allocate(domain.OrderLine{OrderID: string(rune('a' + i)), SKU: "LAMP", Qty: 1})
		must(t, err)
	}
	must(t, a.Commit(ctx))
	var conflict *service.ConflictError
	if err := b.Commit(ctx); !errors.As(err, &conflict) {
		t.Fatalf("err = %v, want ConflictError", err)
	}
}
