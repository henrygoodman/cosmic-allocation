package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/logging"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/memory"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/postgres"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/bootstrap"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

// newStore connects to a new, empty database that is dropped after the test. The PG* variables say
// which server to use; whatever is already on it is left alone.
func newStore(t *testing.T) *postgres.Store {
	t.Helper()
	if os.Getenv("TEST_POSTGRES") == "" {
		t.Skip("set TEST_POSTGRES=1 and the PG* variables to run")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, "")
	must(t, err)
	name := fmt.Sprintf("allocation_test_%d", time.Now().UnixNano())
	_, err = admin.Exec(ctx, "CREATE DATABASE "+name)
	must(t, err)
	t.Cleanup(func() {
		_, err := admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		if err != nil {
			t.Errorf("drop %s: %v", name, err)
		}
		_ = admin.Close(ctx)
	})

	schema, err := os.ReadFile("../../../../../db/migrations/001_init.sql")
	must(t, err)
	t.Setenv("PGDATABASE", name)
	db, err := pgx.Connect(ctx, "")
	must(t, err)
	_, err = db.Exec(ctx, string(schema))
	must(t, err)
	must(t, db.Close(ctx))

	store, err := postgres.Connect(ctx)
	must(t, err)
	t.Cleanup(store.Close)
	return store
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type adapter interface {
	service.UnitOfWorkFactory
	service.Views
}

// run sends commands through the real handlers on top of a store.
func run(t *testing.T, store adapter, commands ...domain.Command) {
	t.Helper()
	bus := bootstrap.MessageBus(&service.Handlers{
		UnitsOfWork:   store,
		Notifications: logging.Notifications{},
		Publisher:     logging.Publisher{},
	})
	for _, c := range commands {
		must(t, bus.Handle(t.Context(), c))
	}
}

// The other tests trust the in-memory store to behave like Postgres. This checks that it does.
func TestBehavesLikeTheInMemoryStore(t *testing.T) {
	eta := time.Date(2030, 1, 15, 0, 0, 0, 0, time.UTC)
	type result struct {
		products            []service.ProductView
		batches             []service.BatchView
		allocations, order1 []service.AllocationView
	}
	play := func(store adapter) (r result) {
		run(t, store,
			domain.CreateBatch{Ref: "late", SKU: "LAMP", Qty: 50, ETA: &eta},
			domain.CreateBatch{Ref: "now", SKU: "LAMP", Qty: 30},
			domain.CreateBatch{Ref: "chairs", SKU: "CHAIR", Qty: 5},
			domain.Allocate{OrderID: "o1", SKU: "LAMP", Qty: 10},
			domain.Allocate{OrderID: "o2", SKU: "LAMP", Qty: 10},
			domain.Allocate{OrderID: "o1", SKU: "CHAIR", Qty: 1},
			domain.Allocate{OrderID: "o3", SKU: "CHAIR", Qty: 99}, // out of stock
			domain.ChangeBatchQuantity{Ref: "now", Qty: 15})       // o2 moves to "late"
		var err error
		r.products, err = store.Products(t.Context())
		must(t, err)
		r.batches, err = store.Batches(t.Context())
		must(t, err)
		r.allocations, err = store.Allocations(t.Context())
		must(t, err)
		r.order1, err = store.AllocationsForOrder(t.Context(), "o1")
		must(t, err)
		return r
	}

	got, want := play(newStore(t)), play(memory.NewStore())
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("postgres: %+v\n  memory: %+v", got, want)
	}
	if len(got.allocations) != 3 || got.allocations[2] != (service.AllocationView{OrderID: "o2", SKU: "LAMP", Qty: 10, BatchRef: "late"}) {
		t.Fatalf("allocations = %+v, want o2 reallocated to late", got.allocations)
	}
}

// begin loads LAMP in a new unit of work and allocates to it, without committing.
func begin(t *testing.T, store *postgres.Store, orderID string) service.UnitOfWork {
	t.Helper()
	uow, err := store.Begin(t.Context())
	must(t, err)
	p, err := uow.Products().Get(t.Context(), "LAMP")
	must(t, err)
	p.Allocate(domain.OrderLine{OrderID: orderID, SKU: "LAMP", Qty: 1})
	return uow
}

// The book's test for chapter 7: two transactions read the same version, and only one may win.
func TestConcurrentUpdatesToAVersionAreNotAllowed(t *testing.T) {
	store := newStore(t)
	run(t, store, domain.CreateBatch{Ref: "b1", SKU: "LAMP", Qty: 10})
	uows := []service.UnitOfWork{begin(t, store, "o1"), begin(t, store, "o2")}

	errs := make(chan error)
	for _, uow := range uows {
		go func() {
			_, err := uow.Commit(context.Background())
			uow.Rollback(context.Background())
			errs <- err
		}()
	}
	a, b := <-errs, <-errs
	if a != nil {
		a, b = b, a
	}
	var conflict *service.ConflictError
	if a != nil || !errors.As(b, &conflict) {
		t.Fatalf("errors = %v and %v, want nil and ConflictError", a, b)
	}
	rows, err := store.Allocations(t.Context())
	must(t, err)
	if len(rows) != 1 {
		t.Fatalf("allocations = %+v, want only the winner's", rows)
	}
}

func TestABatchReferenceCannotBeReusedByAnotherSKU(t *testing.T) {
	store := newStore(t)
	run(t, store, domain.CreateBatch{Ref: "b1", SKU: "LAMP", Qty: 10})
	uow, err := store.Begin(t.Context())
	must(t, err)
	defer uow.Rollback(t.Context())
	uow.Products().Add(&domain.Product{SKU: "CHAIR", Batches: []*domain.Batch{domain.NewBatch("b1", "CHAIR", 5, nil)}})
	var duplicate *domain.DuplicateBatchError
	if _, err := uow.Commit(t.Context()); !errors.As(err, &duplicate) {
		t.Fatalf("err = %v, want DuplicateBatchError", err)
	}
}

func TestRollbackDiscardsChanges(t *testing.T) {
	store := newStore(t)
	run(t, store, domain.CreateBatch{Ref: "b1", SKU: "LAMP", Qty: 10})
	begin(t, store, "o1").Rollback(t.Context())
	rows, err := store.Allocations(t.Context())
	must(t, err)
	if len(rows) != 0 {
		t.Fatalf("allocations = %+v, want none", rows)
	}
}
