package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHappyPathAndErrors(t *testing.T) {
	h := newHandler()
	post := func(path, body string) (int, map[string]string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
		var out map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	if code, _ := post("/batches", `{"ref":"b1","sku":"LAMP","qty":5,"eta":null}`); code != 201 {
		t.Fatalf("add batch: %d", code)
	}
	if code, body := post("/allocate", `{"orderid":"o1","sku":"LAMP","qty":3}`); code != 201 || body["batchref"] != "b1" {
		t.Fatalf("allocate: %d %v", code, body)
	}
	if code, body := post("/allocate", `{"orderid":"o2","sku":"LAMP","qty":3}`); code != 400 || body["message"] != "Out of stock for sku LAMP" {
		t.Fatalf("out of stock: %d %v", code, body)
	}
	if code, body := post("/allocate", `{"orderid":"o3","sku":"NOPE","qty":1}`); code != 400 || body["message"] != "Invalid sku NOPE" {
		t.Fatalf("invalid sku: %d %v", code, body)
	}
	if code, _ := post("/allocate", `{"orderid":"o4","sku":"LAMP","qty":0}`); code != 400 {
		t.Fatalf("qty 0: %d", code)
	}
	if code, _ := post("/allocate", `not json`); code != 400 {
		t.Fatalf("bad json: %d", code)
	}
}
