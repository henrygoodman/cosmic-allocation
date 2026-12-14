// Package domain is the domain model: no I/O, no framework types. Mirrors Cosmic Python chapters 1 and 7.
package domain

import (
	"fmt"
	"sort"
	"time"
)

// OrderLine is a value object: comparable, so it can be a map key and is equal by value.
type OrderLine struct {
	OrderID string
	SKU     string
	Qty     int
}

type OutOfStockError struct{ SKU string }

func (e *OutOfStockError) Error() string { return fmt.Sprintf("Out of stock for sku %s", e.SKU) }

// Batch is an entity identified by its reference. A nil ETA means it is already in the warehouse.
type Batch struct {
	Reference         string
	SKU               string
	ETA               *time.Time
	purchasedQuantity int
	allocations       map[OrderLine]struct{}
}

func NewBatch(reference, sku string, qty int, eta *time.Time) *Batch {
	return &Batch{Reference: reference, SKU: sku, ETA: eta, purchasedQuantity: qty, allocations: map[OrderLine]struct{}{}}
}

// RestoreBatch rebuilds a batch from storage with its existing allocations (no availability check).
func RestoreBatch(reference, sku string, qty int, eta *time.Time, lines []OrderLine) *Batch {
	b := NewBatch(reference, sku, qty, eta)
	for _, l := range lines {
		b.allocations[l] = struct{}{}
	}
	return b
}

func (b *Batch) PurchasedQuantity() int { return b.purchasedQuantity }

// Allocations returns the allocated lines in a stable order.
func (b *Batch) Allocations() []OrderLine {
	lines := make([]OrderLine, 0, len(b.allocations))
	for l := range b.allocations {
		lines = append(lines, l)
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].OrderID < lines[j].OrderID })
	return lines
}

func (b *Batch) AllocatedQuantity() int {
	total := 0
	for l := range b.allocations {
		total += l.Qty
	}
	return total
}

func (b *Batch) AvailableQuantity() int { return b.purchasedQuantity - b.AllocatedQuantity() }

func (b *Batch) CanAllocate(line OrderLine) bool {
	return b.SKU == line.SKU && b.AvailableQuantity() >= line.Qty
}

func (b *Batch) Allocate(line OrderLine) {
	if b.CanAllocate(line) {
		b.allocations[line] = struct{}{}
	}
}

func (b *Batch) Deallocate(line OrderLine) { delete(b.allocations, line) }

// before reports whether b is preferred over other: in-stock batches first, then earliest ETA.
func (b *Batch) before(other *Batch) bool {
	switch {
	case b.ETA == nil:
		return other.ETA != nil
	case other.ETA == nil:
		return false
	default:
		return b.ETA.Before(*other.ETA)
	}
}

func (b *Batch) clone() *Batch {
	return RestoreBatch(b.Reference, b.SKU, b.purchasedQuantity, b.ETA, b.Allocations())
}

// Product is the aggregate root: all batches of one SKU change together, guarded by VersionNumber.
type Product struct {
	SKU           string
	Batches       []*Batch
	VersionNumber int
}

func (p *Product) Allocate(line OrderLine) (string, error) {
	var best *Batch
	for _, b := range p.Batches {
		if b.CanAllocate(line) && (best == nil || b.before(best)) {
			best = b
		}
	}
	if best == nil {
		return "", &OutOfStockError{SKU: line.SKU}
	}
	best.Allocate(line)
	p.VersionNumber++
	return best.Reference, nil
}

// Clone is a deep copy, so an in-memory store behaves like a database (changes invisible until commit).
func (p *Product) Clone() *Product {
	batches := make([]*Batch, len(p.Batches))
	for i, b := range p.Batches {
		batches[i] = b.clone()
	}
	return &Product{SKU: p.SKU, Batches: batches, VersionNumber: p.VersionNumber}
}
