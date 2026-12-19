// Command allocation is the composition root: the only place that chooses concrete adapters
// (dependency injection by hand).
//
//	STORE=memory   (default) in-process store, nothing to set up
//	STORE=postgres uses PGHOST, PGPORT, PGUSER, PGPASSWORD, PGDATABASE
//	PORT           HTTP port, default 8080
package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/logging"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/memory"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/postgres"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/bootstrap"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/entrypoints/httpapi"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

func main() {
	store := getenv("STORE", "memory")
	// Each adapter is both the write side (units of work) and the read side (views).
	var adapter interface {
		service.UnitOfWorkFactory
		service.Views
	}
	switch store {
	case "memory":
		adapter = memory.NewStore()
	case "postgres":
		pg, err := postgres.Connect(context.Background())
		if err != nil {
			log.Fatalf("could not connect to Postgres: %v", err)
		}
		defer pg.Close()
		adapter = pg
	default:
		log.Fatalf("unknown STORE %q; use memory or postgres", store)
	}

	port := getenv("PORT", "8080")
	log.Printf("allocation (go, %s store) listening on :%s", store, port)
	bus := bootstrap.MessageBus(&service.Handlers{UnitsOfWork: adapter, Notifications: logging.Notifications{}})
	log.Fatal(http.ListenAndServe(":"+port, httpapi.NewHandler(bus, adapter)))
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
