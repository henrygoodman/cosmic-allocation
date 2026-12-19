// Package domain is the domain model: no I/O, no framework types. Mirrors Cosmic Python chapters 1 and 7 to 9.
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

// DuplicateBatchError means the reference is taken, by a batch of this SKU or any other.
type DuplicateBatchError struct{ Ref string }

func (e *DuplicateBatchError) Error() string { return fmt.Sprintf("Batch %s already exists", e.Ref) }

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

// deallocateOne removes one line and returns it. The book pops an arbitrary one; taking the last by
// order ID makes the result predictable. The batch must have allocations.
func (b *Batch) deallocateOne() OrderLine {
	lines := b.Allocations()
	line := lines[len(lines)-1]
	b.Deallocate(line)
	return line
}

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
// It records what happened to it as events, which the unit of work hands over on commit.
type Product struct {
	SKU           string
	Batches       []*Batch
	VersionNumber int
	events        []Event
}

// AddBatch can only see this product's batches. The store rejects references used by another SKU.
func (p *Product) AddBatch(batch *Batch) error {
	for _, b := range p.Batches {
		if b.Reference == batch.Reference {
			return &DuplicateBatchError{Ref: batch.Reference}
		}
	}
	p.Batches = append(p.Batches, batch)
	p.VersionNumber++
	return nil
}

// Allocate puts the line in the best batch that can take all of it and returns that batch's
// reference, or false if none can. Either way it records an event.
func (p *Product) Allocate(line OrderLine) (batchRef string, ok bool) {
	var best *Batch
	for _, b := range p.Batches {
		if b.CanAllocate(line) && (best == nil || b.before(best)) {
			best = b
		}
	}
	if best == nil {
		p.events = append(p.events, OutOfStock{SKU: line.SKU})
		return "", false
	}
	best.Allocate(line)
	p.VersionNumber++
	p.events = append(p.events, Allocated{OrderID: line.OrderID, SKU: line.SKU, Qty: line.Qty, BatchRef: best.Reference})
	return best.Reference, true
}

// ChangeBatchQuantity corrects how much a batch holds. If it is now over-allocated, lines are
// deallocated until it fits, each recording an event so that it can be allocated again elsewhere.
func (p *Product) ChangeBatchQuantity(batchRef string, qty int) {
	for _, b := range p.Batches {
		if b.Reference != batchRef {
			continue
		}
		b.purchasedQuantity = qty
		for b.AvailableQuantity() < 0 && len(b.allocations) > 0 {
			p.events = append(p.events, Deallocated(b.deallocateOne()))
		}
		p.VersionNumber++
		return
	}
}

// PopEvents returns the events recorded so far and forgets them, so each is handled once.
func (p *Product) PopEvents() []Event {
	events := p.events
	p.events = nil
	return events
}

// Clone is a deep copy, so an in-memory store behaves like a database (changes invisible until commit).
// Events are not copied: they are news about this instance, not part of its state.
func (p *Product) Clone() *Product {
	batches := make([]*Batch, len(p.Batches))
	for i, b := range p.Batches {
		batches[i] = b.clone()
	}
	return &Product{SKU: p.SKU, Batches: batches, VersionNumber: p.VersionNumber}
}
