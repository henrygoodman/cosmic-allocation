// Command eventconsumer listens for commands from other systems on Redis (REDIS_ADDR). It is a second
// entrypoint to the same service layer, so run it with STORE=postgres to share data with the API.
package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/bootstrap"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/entrypoints/redisconsumer"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.FromEnv(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()
	if app.Redis == nil {
		log.Fatal("REDIS_ADDR is required")
	}
	if err := redisconsumer.Run(ctx, app.Redis, app.Bus); err != nil {
		log.Fatal(err)
	}
}
