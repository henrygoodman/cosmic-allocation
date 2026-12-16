// Package httpapi is the HTTP entrypoint (net/http): JSON to service calls, errors to status
// codes, no business logic. The contract is ../../api/openapi.yaml, served at /openapi.yaml with
// Swagger UI at /docs (see docs.go).
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"
)

// NewHandler takes the write side (svc) and the read side (views).
func NewHandler(svc *service.Service, views service.Views) http.Handler {
	mux := http.NewServeMux()
	registerDocs(mux)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "backend": "go"})
	})
	mux.HandleFunc("GET /products", list(views.Products))
	mux.HandleFunc("GET /batches", list(views.Batches))
	mux.HandleFunc("GET /allocations", list(views.Allocations))
	mux.HandleFunc("POST /batches", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Ref string  `json:"ref"`
			SKU string  `json:"sku"`
			Qty *int    `json:"qty"`
			ETA *string `json:"eta"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.Ref == "" || req.SKU == "" || req.Qty == nil {
			writeError(w, http.StatusBadRequest, "ref, sku and qty are required")
			return
		}
		if *req.Qty < 0 {
			writeError(w, http.StatusBadRequest, "qty must not be negative")
			return
		}
		var eta *time.Time
		if req.ETA != nil {
			t, err := time.Parse(time.DateOnly, *req.ETA)
			if err != nil {
				writeError(w, http.StatusBadRequest, "eta must be a date like 2030-01-15")
				return
			}
			eta = &t
		}
		if err := svc.AddBatch(r.Context(), req.Ref, req.SKU, *req.Qty, eta); err != nil {
			writeServiceError(w, err)
			return
		}
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("POST /allocate", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			OrderID string `json:"orderid"`
			SKU     string `json:"sku"`
			Qty     *int   `json:"qty"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.OrderID == "" || req.SKU == "" || req.Qty == nil {
			writeError(w, http.StatusBadRequest, "orderid, sku and qty are required")
			return
		}
		if *req.Qty < 1 {
			writeError(w, http.StatusBadRequest, "qty must be at least 1")
			return
		}
		ref, err := svc.Allocate(r.Context(), req.OrderID, req.SKU, *req.Qty)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"batchref": ref})
	})
	return mux
}

// list serves a view as a JSON array.
func list[T any](view func(context.Context) ([]T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := view(r.Context())
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func writeServiceError(w http.ResponseWriter, err error) {
	var invalid *service.InvalidSKUError
	var oos *domain.OutOfStockError
	var conflict *service.ConflictError
	switch {
	case errors.As(err, &invalid), errors.As(err, &oos):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.As(err, &conflict):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"message": message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
