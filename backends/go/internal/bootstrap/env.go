package bootstrap

import (
	"context"
	"fmt"
	"os"

	goredis "github.com/redis/go-redis/v9"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/email"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/logging"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/memory"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/postgres"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/redis"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

// App is what an entrypoint needs: the write side, the read side and the Redis connection.
type App struct {
	Bus     *service.MessageBus
	Views   service.Views
	Redis   *goredis.Client // nil unless REDIS_ADDR is set
	closers []func()
}

func (a *App) Close() {
	for _, closer := range a.closers {
		closer()
	}
}

// FromEnv builds the app with real adapters.
//
//	STORE=memory   (default) in-process store, nothing to set up
//	STORE=postgres uses PGHOST, PGPORT, PGUSER, PGPASSWORD, PGDATABASE
//	SMTP_ADDR      host:port to send notifications to; logged if unset
//	REDIS_ADDR     host:port to publish events to; logged if unset
func FromEnv(ctx context.Context) (*App, error) {
	app := &App{}
	handlers := &service.Handlers{Notifications: logging.Notifications{}, Publisher: logging.Publisher{}}

	switch store := Getenv("STORE", "memory"); store {
	case "memory":
		mem := memory.NewStore()
		handlers.UnitsOfWork, app.Views = mem, mem
	case "postgres":
		pg, err := postgres.Connect(ctx)
		if err != nil {
			return nil, fmt.Errorf("could not connect to Postgres: %w", err)
		}
		handlers.UnitsOfWork, app.Views = pg, pg
		app.closers = append(app.closers, pg.Close)
	default:
		return nil, fmt.Errorf("unknown STORE %q; use memory or postgres", store)
	}

	if addr := os.Getenv("SMTP_ADDR"); addr != "" {
		handlers.Notifications = email.Notifications{Addr: addr}
	}

	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		app.Redis = goredis.NewClient(&goredis.Options{Addr: addr})
		app.closers = append(app.closers, func() { _ = app.Redis.Close() })
		handlers.Publisher = redis.Publisher{Client: app.Redis}
	}

	app.Bus = MessageBus(handlers)
	return app, nil
}

func Getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
