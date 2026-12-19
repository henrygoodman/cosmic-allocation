package service

import "context"

// Views is the read side (CQRS, Cosmic Python chapter 12). Queries return flat rows shaped for the
// API and skip the unit of work, the repositories and the domain model: the Postgres adapter is
// plain SQL. Results are never nil, so they encode as [] when empty.
type Views interface {
	Products(ctx context.Context) ([]ProductView, error)
	Batches(ctx context.Context) ([]BatchView, error)
	Allocations(ctx context.Context) ([]AllocationView, error)
	AllocationsForOrder(ctx context.Context, orderID string) ([]AllocationView, error)
}

type ProductView struct {
	SKU      string `json:"sku"`
	InStock  int    `json:"instock"`
	Incoming int    `json:"incoming"`
}

type BatchView struct {
	Ref       string  `json:"ref"`
	SKU       string  `json:"sku"`
	Qty       int     `json:"qty"`
	Available int     `json:"available"`
	ETA       *string `json:"eta"` // YYYY-MM-DD
}

type AllocationView struct {
	OrderID  string `json:"orderid"`
	SKU      string `json:"sku"`
	Qty      int    `json:"qty"`
	BatchRef string `json:"batchref"`
}
