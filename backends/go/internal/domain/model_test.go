package domain

import (
	"slices"
	"testing"
	"time"
)

func line(id string, qty int) OrderLine { return OrderLine{OrderID: id, SKU: "LAMP", Qty: qty} }

func day(d int) *time.Time {
	t := time.Date(2030, 1, d, 0, 0, 0, 0, time.UTC)
	return &t
}

func TestAllocatingReducesAvailableQuantity(t *testing.T) {
	b := NewBatch("b1", "LAMP", 20, nil)
	b.Allocate(line("o1", 2))
	if got := b.AvailableQuantity(); got != 18 {
		t.Fatalf("available = %d, want 18", got)
	}
}

func TestCannotAllocateMoreThanAvailableOrWrongSKU(t *testing.T) {
	b := NewBatch("b1", "LAMP", 1, nil)
	if b.CanAllocate(line("o1", 2)) {
		t.Error("allocated more than available")
	}
	if b.CanAllocate(OrderLine{OrderID: "o1", SKU: "CHAIR", Qty: 1}) {
		t.Error("allocated the wrong sku")
	}
}

func TestAllocationIsIdempotent(t *testing.T) {
	b := NewBatch("b1", "LAMP", 20, nil)
	b.Allocate(line("o1", 2))
	b.Allocate(line("o1", 2))
	if got := b.AvailableQuantity(); got != 18 {
		t.Fatalf("available = %d, want 18", got)
	}
}

func TestPrefersInStockThenEarliestETA(t *testing.T) {
	p := &Product{SKU: "LAMP", Batches: []*Batch{
		NewBatch("later", "LAMP", 10, day(20)),
		NewBatch("soon", "LAMP", 10, day(2)),
		NewBatch("in-stock", "LAMP", 10, nil),
	}}
	if ref, _ := p.Allocate(line("o1", 1)); ref != "in-stock" {
		t.Fatalf("got %q, want in-stock", ref)
	}
	if ref, _ := p.Allocate(line("o2", 10)); ref != "soon" {
		t.Fatalf("got %q, want soon", ref)
	}
}

func TestAllocateRecordsAnEventAndBumpsTheVersion(t *testing.T) {
	p := &Product{SKU: "LAMP", Batches: []*Batch{NewBatch("b1", "LAMP", 1, nil)}, VersionNumber: 7}
	if ref, ok := p.Allocate(line("o1", 1)); !ok || ref != "b1" || p.VersionNumber != 8 {
		t.Fatalf("ref %q, ok %v, version %d", ref, ok, p.VersionNumber)
	}
	if ref, ok := p.Allocate(line("o2", 1)); ok || ref != "" || p.VersionNumber != 8 {
		t.Fatalf("out of stock: ref %q, ok %v, version %d", ref, ok, p.VersionNumber)
	}
	want := []Event{Allocated{OrderID: "o1", SKU: "LAMP", Qty: 1, BatchRef: "b1"}, OutOfStock{SKU: "LAMP"}}
	if got := p.PopEvents(); !slices.Equal(got, want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
	if got := p.PopEvents(); len(got) != 0 {
		t.Fatalf("events popped twice: %+v", got)
	}
}

func TestShrinkingABatchDeallocatesOnlyWhatNoLongerFits(t *testing.T) {
	p := &Product{SKU: "LAMP", Batches: []*Batch{NewBatch("b1", "LAMP", 30, nil)}}
	for _, id := range []string{"o1", "o2", "o3"} {
		p.Allocate(line(id, 10))
	}
	p.PopEvents()

	p.ChangeBatchQuantity("b1", 25)

	if got := p.Batches[0].AvailableQuantity(); got != 5 {
		t.Fatalf("available = %d, want 5", got)
	}
	if got, want := p.PopEvents(), []Event{Deallocated{OrderID: "o3", SKU: "LAMP", Qty: 10}}; !slices.Equal(got, want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
}
