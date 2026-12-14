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

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/memory"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/postgres"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/entrypoints/httpapi"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

func main() {
	store := getenv("STORE", "memory")
	var uows service.UnitOfWorkFactory
	switch store {
	case "memory":
		uows = memory.NewStore()
	case "postgres":
		pg, err := postgres.Connect(context.Background())
		if err != nil {
			log.Fatalf("could not connect to Postgres: %v", err)
		}
		defer pg.Close()
		uows = pg
	default:
		log.Fatalf("unknown STORE %q; use memory or postgres", store)
	}

	port := getenv("PORT", "8080")
	log.Printf("allocation (go, %s store) listening on :%s", store, port)
	log.Fatal(http.ListenAndServe(":"+port, httpapi.NewHandler(service.New(uows))))
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
