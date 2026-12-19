package redisconsumer_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/logging"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/memory"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/redis"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/bootstrap"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/entrypoints/redisconsumer"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

// The book's end-to-end test: shrink a batch through one Redis channel, and hear about the
// reallocation on another.
func TestChangingABatchQuantityLeadsToAReallocation(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client := goredis.NewClient(&goredis.Options{Addr: addr})
	defer client.Close()

	bus := bootstrap.MessageBus(&service.Handlers{
		UnitsOfWork:   memory.NewStore(),
		Notifications: logging.Notifications{},
		Publisher:     redis.Publisher{Client: client},
	})
	for _, c := range []domain.Command{
		domain.CreateBatch{Ref: "consumer-test-old", SKU: "LAMP", Qty: 10},
		domain.Allocate{OrderID: "consumer-test-order", SKU: "LAMP", Qty: 10},
		domain.CreateBatch{Ref: "consumer-test-new", SKU: "LAMP", Qty: 10},
	} {
		if err := bus.Handle(ctx, c); err != nil {
			t.Fatal(err)
		}
	}

	allocated := client.Subscribe(ctx, "line_allocated")
	defer allocated.Close()
	if _, err := allocated.Receive(ctx); err != nil {
		t.Fatal(err)
	}
	go redisconsumer.Run(ctx, client, bus)

	// Pub/sub drops messages sent before the consumer has subscribed, so keep sending until the result
	// shows up. Setting a quantity twice is harmless, and invalid messages must not stop the consumer.
	go func() {
		for ctx.Err() == nil {
			for _, payload := range []string{`not json`, `{"batchref":"consumer-test-old"}`, `{"batchref":"consumer-test-old","qty":5}`} {
				client.Publish(ctx, "change_batch_quantity", payload)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()

	for {
		m, err := allocated.ReceiveMessage(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(m.Payload), &got); err != nil {
			t.Fatal(err)
		}
		if got["orderid"] != "consumer-test-order" {
			continue // someone else's, if this Redis is shared
		}
		if got["batchref"] != "consumer-test-new" || got["sku"] != "LAMP" || got["qty"] != 10.0 {
			t.Fatalf("published %s", m.Payload)
		}
		return
	}
}
