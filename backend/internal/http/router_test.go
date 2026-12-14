package http

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestHealthHandler(t *testing.T) {
	r := httptest.NewRecorder()
	NewRouter(nil).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/health", nil))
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

func TestOriginMiddlewareRejectsMissingOrMismatchedOrigin(t *testing.T) {
	handler := originMiddleware("http://localhost:5173")(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
	)
	for _, test := range []struct {
		name   string
		origin string
	}{
		{name: "missing origin"},
		{name: "mismatched origin", origin: "https://attacker.example"},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
			if test.origin != "" {
				req.Header.Set("Origin", test.origin)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
			}
			if response.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("unexpected CORS response header")
			}
		})
	}
}

func TestReadyHandler(t *testing.T) {
	t.Run("unreachable database", func(t *testing.T) {
		r := httptest.NewRecorder()
		pool, err := pgxpool.New(
			context.Background(),
			"postgres://nobody:bad@127.0.0.1:1/unreachable?sslmode=disable",
		)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		NewRouter(pool).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/ready", nil))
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
		pool := testingDatabasePool(t)
		defer pool.Close()
		r := httptest.NewRecorder()
		NewRouter(pool).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/ready", nil))
		if r.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", r.Code, http.StatusOK)
		}
	})
}

func testingDatabasePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := ""
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		url = v
	}
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; requires real PostgreSQL")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("create test database pool: %v", err)
	}
	return pool
}
