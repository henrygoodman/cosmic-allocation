// Command allocation serves the HTTP API on PORT (default 8080). See bootstrap.FromEnv for the other
// settings.
package main

import (
	"context"
	"log"
	"net/http"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/bootstrap"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/entrypoints/httpapi"
)

func main() {
	app, err := bootstrap.FromEnv(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()

	port := bootstrap.Getenv("PORT", "8080")
	log.Printf("allocation (go, %s store) listening on :%s", bootstrap.Getenv("STORE", "memory"), port)
	log.Fatal(http.ListenAndServe(":"+port, httpapi.NewHandler(app.Bus, app.Views)))
}
