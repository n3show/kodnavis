package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestHealthHandler(t *testing.T) {
	r := httptest.NewRecorder()
	NewRouter("postgres://invalid").ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", r.Code, http.StatusOK)
	}
	var body map[string]string
	if err := json.Unmarshal(r.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("body = %v", body)
	}
}

func TestReadyHandler(t *testing.T) {
	t.Run("unreachable database", func(t *testing.T) {
		r := httptest.NewRecorder()
		NewRouter("postgres://nobody:bad@127.0.0.1:1/unreachable?sslmode=disable").ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/ready", nil))
		if r.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want %d", r.Code, http.StatusServiceUnavailable)
		}
		var body map[string]map[string]string
		if err := json.Unmarshal(r.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["error"]["code"] != "not_ready" {
			t.Fatalf("body = %v", body)
		}
	})
	t.Run("reachable database", func(t *testing.T) {
		dbURL := testingDatabaseURL(t)
		r := httptest.NewRecorder()
		NewRouter(dbURL).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/ready", nil))
		if r.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", r.Code, http.StatusOK)
		}
	})
}

func testingDatabaseURL(t *testing.T) string {
	t.Helper()
	url := ""
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		url = v
	}
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; requires real PostgreSQL")
	}
	return url
}
