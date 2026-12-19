// Package redis publishes domain events to other systems over Redis pub/sub (chapter 11).
package redis

import (
	"context"
	"encoding/json"
	"fmt"

	goredis "github.com/redis/go-redis/v9"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
)

const lineAllocated = "line_allocated"

type Publisher struct {
	Client *goredis.Client
}

// PublishAllocated spells out the JSON rather than encoding the domain event, so that renaming a
// field in the domain cannot break other systems.
func (p Publisher) PublishAllocated(ctx context.Context, e domain.Allocated) error {
	body, err := json.Marshal(struct {
		OrderID  string `json:"orderid"`
		SKU      string `json:"sku"`
		Qty      int    `json:"qty"`
		BatchRef string `json:"batchref"`
	}(e))
	if err != nil {
		return err
	}
	if err := p.Client.Publish(ctx, lineAllocated, body).Err(); err != nil {
		return fmt.Errorf("publish to %s: %w", lineAllocated, err)
	}
	return nil
}
