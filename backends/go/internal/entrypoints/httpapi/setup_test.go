package httpapi_test

import (
	"net/http"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/logging"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/memory"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/bootstrap"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/entrypoints/httpapi"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

// newHandler is the whole HTTP app on an empty in-memory store.
func newHandler() http.Handler {
	store := memory.NewStore()
	bus := bootstrap.MessageBus(&service.Handlers{
		UnitsOfWork:   store,
		Notifications: logging.Notifications{},
		Publisher:     logging.Publisher{},
	})
	return httpapi.NewHandler(bus, store)
}
