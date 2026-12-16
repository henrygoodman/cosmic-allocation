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

func TestServesSpecAndDocs(t *testing.T) {
	store := memory.NewStore()
	h := httpapi.NewHandler(service.New(store), store)
	for _, tc := range []struct{ path, contentType, needle string }{
		{"/openapi.yaml", "application/yaml", "title: Allocation API"},
		{"/docs", "text/html; charset=utf-8", "swagger-ui"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != 200 || rec.Header().Get("Content-Type") != tc.contentType || !strings.Contains(rec.Body.String(), tc.needle) {
			t.Errorf("%s: %d %q", tc.path, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}
