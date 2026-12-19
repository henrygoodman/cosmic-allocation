// Service tests send commands to the bus and check what can be seen from outside, as the book does
// from chapter 9 on. Only the edges are fake: an in-memory store, and notifications and published events
// that are only recorded.
package service_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/memory"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/bootstrap"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

// app is the service layer with fake edges.
type app struct {
	*service.MessageBus
	store     *memory.Store
	sent      []string // notifications
	published []domain.Allocated
	fail      int // how many of the next notifications fail
	tries     int
}

func newApp() *app {
	a := &app{store: memory.NewStore()}
	a.MessageBus = bootstrap.MessageBus(&service.Handlers{UnitsOfWork: a.store, Notifications: a, Publisher: a})
	return a
}

func (a *app) Send(_ context.Context, destination, message string) error {
	a.tries++
	if a.fail > 0 {
		a.fail--
		return errors.New("mail server is down")
	}
	a.sent = append(a.sent, destination+": "+message)
	return nil
}

func (a *app) PublishAllocated(_ context.Context, event domain.Allocated) error {
	a.published = append(a.published, event)
	return nil
}

func (a *app) must(t *testing.T, commands ...domain.Command) {
	t.Helper()
	for _, c := range commands {
		if err := a.Handle(t.Context(), c); err != nil {
			t.Fatalf("%T%+v: %v", c, c, err)
		}
	}
}

// wantAllocations checks "order in batch" pairs, ordered by order ID.
func (a *app) wantAllocations(t *testing.T, want ...string) {
	t.Helper()
	rows, _ := a.store.Allocations(t.Context())
	var got []string
	for _, r := range rows {
		got = append(got, r.OrderID+" in "+r.BatchRef)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("allocations = %v, want %v", got, want)
	}
}

func TestAllocatePersistsAndPublishes(t *testing.T) {
	a := newApp()
	a.must(t,
		domain.CreateBatch{Ref: "b1", SKU: "LAMP", Qty: 100},
		domain.Allocate{OrderID: "o1", SKU: "LAMP", Qty: 10},
		domain.CreateBatch{Ref: "b2", SKU: "LAMP", Qty: 100},
		domain.Allocate{OrderID: "o2", SKU: "LAMP", Qty: 95}) // b1 has 90 left
	a.wantAllocations(t, "o1 in b1", "o2 in b2")
	if want := (domain.Allocated{OrderID: "o2", SKU: "LAMP", Qty: 95, BatchRef: "b2"}); len(a.published) != 2 || a.published[1] != want {
		t.Fatalf("published = %+v, want the last to be %+v", a.published, want)
	}
}

func TestInvalidReferencesAreErrors(t *testing.T) {
	a := newApp()
	var sku *service.InvalidSKUError
	if err := a.Handle(t.Context(), domain.Allocate{OrderID: "o1", SKU: "NOPE", Qty: 1}); !errors.As(err, &sku) {
		t.Errorf("err = %v, want InvalidSKUError", err)
	}
	var ref *service.InvalidBatchRefError
	if err := a.Handle(t.Context(), domain.ChangeBatchQuantity{Ref: "nope", Qty: 1}); !errors.As(err, &ref) {
		t.Errorf("err = %v, want InvalidBatchRefError", err)
	}
}

func TestOutOfStockSendsANotification(t *testing.T) {
	a := newApp()
	a.must(t,
		domain.CreateBatch{Ref: "b1", SKU: "LAMP", Qty: 1},
		domain.Allocate{OrderID: "o1", SKU: "LAMP", Qty: 2})
	a.wantAllocations(t)
	if want := []string{"stock@example.com: Out of stock for LAMP"}; !slices.Equal(a.sent, want) {
		t.Fatalf("sent = %v, want %v", a.sent, want)
	}
}

func TestShrinkingABatchReallocatesItsLines(t *testing.T) {
	a := newApp()
	a.must(t,
		domain.CreateBatch{Ref: "b1", SKU: "LAMP", Qty: 50},
		domain.CreateBatch{Ref: "b2", SKU: "LAMP", Qty: 20},
		domain.Allocate{OrderID: "o1", SKU: "LAMP", Qty: 20},
		domain.Allocate{OrderID: "o2", SKU: "LAMP", Qty: 20})
	a.wantAllocations(t, "o1 in b1", "o2 in b1")

	a.must(t, domain.ChangeBatchQuantity{Ref: "b1", Qty: 25})
	a.wantAllocations(t, "o1 in b1", "o2 in b2")

	// Nothing has room for o1 now: ChangeBatchQuantity -> Deallocated -> OutOfStock -> notification.
	a.must(t, domain.ChangeBatchQuantity{Ref: "b1", Qty: 5})
	a.wantAllocations(t, "o2 in b2")
	if len(a.sent) != 1 {
		t.Fatalf("sent = %v, want one notification", a.sent)
	}
}

func TestFailingEventHandlersAreRetriedAndNeverFailTheCommand(t *testing.T) {
	for _, tc := range []struct{ fail, sent int }{{fail: 2, sent: 1}, {fail: 3, sent: 0}} {
		a := newApp()
		a.fail = tc.fail
		a.must(t,
			domain.CreateBatch{Ref: "b1", SKU: "LAMP", Qty: 1},
			domain.Allocate{OrderID: "o1", SKU: "LAMP", Qty: 2})
		if a.tries != 3 || len(a.sent) != tc.sent {
			t.Errorf("%d failures: %d tries, %d sent; want 3 and %d", tc.fail, a.tries, len(a.sent), tc.sent)
		}
	}
}

// allocateInNewUnitOfWork changes a product without committing.
func allocateInNewUnitOfWork(t *testing.T, store *memory.Store, orderID string) service.UnitOfWork {
	t.Helper()
	uow, err := store.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	p, err := uow.Products().Get(t.Context(), "LAMP")
	if err != nil {
		t.Fatal(err)
	}
	p.Allocate(domain.OrderLine{OrderID: orderID, SKU: "LAMP", Qty: 1})
	return uow
}

func TestRollbackDoesNotPersist(t *testing.T) {
	a := newApp()
	a.must(t, domain.CreateBatch{Ref: "b1", SKU: "LAMP", Qty: 10})
	allocateInNewUnitOfWork(t, a.store, "o1").Rollback(t.Context())
	a.wantAllocations(t)
}

func TestConcurrentUpdateIsAConflictAndRaisesNoEvents(t *testing.T) {
	a := newApp()
	a.must(t, domain.CreateBatch{Ref: "b1", SKU: "LAMP", Qty: 10})
	first := allocateInNewUnitOfWork(t, a.store, "o1")
	second := allocateInNewUnitOfWork(t, a.store, "o2")

	if events, err := first.Commit(t.Context()); err != nil || len(events) != 1 {
		t.Fatalf("first commit: %v, %v", events, err)
	}
	var conflict *service.ConflictError
	if events, err := second.Commit(t.Context()); !errors.As(err, &conflict) || events != nil {
		t.Fatalf("second commit: %v, %v; want ConflictError and no events", events, err)
	}
	a.wantAllocations(t, "o1 in b1")
}

func TestABatchReferenceCannotBeReused(t *testing.T) {
	a := newApp()
	a.must(t,
		domain.CreateBatch{Ref: "b1", SKU: "LAMP", Qty: 10},
		domain.Allocate{OrderID: "o1", SKU: "LAMP", Qty: 1},
		domain.CreateBatch{Ref: "b2", SKU: "CHAIR", Qty: 10})
	for _, sku := range []string{"LAMP", "CHAIR", "NEW"} {
		var duplicate *domain.DuplicateBatchError
		if err := a.Handle(t.Context(), domain.CreateBatch{Ref: "b1", SKU: sku, Qty: 5}); !errors.As(err, &duplicate) {
			t.Errorf("%s: err = %v, want DuplicateBatchError", sku, err)
		}
	}
	a.wantAllocations(t, "o1 in b1")
}
