package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/adapters/memory"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/entrypoints/httpapi"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

func TestViewsShowStockAndAllocations(t *testing.T) {
	store := memory.NewStore()
	h := httpapi.NewHandler(service.New(store), store)
	call := func(method, path, body string) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		return strings.TrimSpace(rec.Body.String())
	}
	if got := call(http.MethodGet, "/products", ""); got != "[]" {
		t.Fatalf("empty store: %s", got)
	}
	call(http.MethodPost, "/batches", `{"ref":"late","sku":"LAMP","qty":10,"eta":"2030-01-15"}`)
	call(http.MethodPost, "/batches", `{"ref":"now","sku":"LAMP","qty":5,"eta":null}`)
	call(http.MethodPost, "/allocate", `{"orderid":"o1","sku":"LAMP","qty":3}`)

	for path, want := range map[string]string{
		"/products": `[{"sku":"LAMP","instock":2,"incoming":10}]`,
		"/batches": `[{"ref":"now","sku":"LAMP","qty":5,"available":2,"eta":null},` +
			`{"ref":"late","sku":"LAMP","qty":10,"available":10,"eta":"2030-01-15"}]`,
		"/allocations": `[{"orderid":"o1","sku":"LAMP","qty":3,"batchref":"now"}]`,
	} {
		if got := call(http.MethodGet, path, ""); got != want {
			t.Errorf("%s:\n got %s\nwant %s", path, got, want)
		}
	}
}
