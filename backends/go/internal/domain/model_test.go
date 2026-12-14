package domain

import (
	"errors"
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

func TestOutOfStockAndVersionBump(t *testing.T) {
	p := &Product{SKU: "LAMP", Batches: []*Batch{NewBatch("b1", "LAMP", 1, nil)}, VersionNumber: 7}
	if _, err := p.Allocate(line("o1", 1)); err != nil {
		t.Fatal(err)
	}
	if p.VersionNumber != 8 {
		t.Fatalf("version = %d, want 8", p.VersionNumber)
	}
	_, err := p.Allocate(line("o2", 1))
	var oos *OutOfStockError
	if !errors.As(err, &oos) || err.Error() != "Out of stock for sku LAMP" {
		t.Fatalf("err = %v, want OutOfStockError", err)
	}
}
