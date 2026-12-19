// Package redisconsumer is the Redis entrypoint (chapter 11): like httpapi it turns messages from
// outside into commands, with no business logic.
package redisconsumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/redis/go-redis/v9"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

const changeBatchQuantity = "change_batch_quantity"

// Run handles messages until ctx is cancelled. Redis pub/sub does not store messages, so any sent
// while nobody is listening are lost; a system that cannot accept that would use a stream or Kafka.
func Run(ctx context.Context, client *redis.Client, bus *service.MessageBus) error {
	sub := client.Subscribe(ctx, changeBatchQuantity)
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil { // wait until Redis confirms the subscription
		return fmt.Errorf("subscribe to %s: %w", changeBatchQuantity, err)
	}
	log.Printf("listening on Redis channel %s", changeBatchQuantity)

	messages := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return nil
		case m, ok := <-messages:
			if !ok {
				return errors.New("redis subscription closed")
			}
			if err := handle(ctx, bus, m.Payload); err != nil {
				log.Printf("%s %s: %v", m.Channel, m.Payload, err)
			}
		}
	}
}

func handle(ctx context.Context, bus *service.MessageBus, payload string) error {
	var msg struct {
		BatchRef string `json:"batchref"`
		Qty      *int   `json:"qty"`
	}
	if err := json.Unmarshal([]byte(payload), &msg); err != nil {
		return err
	}
	if msg.BatchRef == "" || msg.Qty == nil || *msg.Qty < 0 {
		return errors.New("batchref and a non-negative qty are required")
	}
	// Over HTTP a conflict is the client's to retry. Here nobody is waiting, so retry ourselves.
	return service.Retry(ctx, func() error {
		return bus.Handle(ctx, domain.ChangeBatchQuantity{Ref: msg.BatchRef, Qty: *msg.Qty})
	})
}
