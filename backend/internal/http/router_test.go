package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kodnavis/kodnavis/internal/auth"
	"github.com/kodnavis/kodnavis/internal/store"
)

type loginValidationRepository struct {
	findCalls      int
	findSessionErr error
	session        store.Session
}

func (r *loginValidationRepository) FindUser(context.Context, string) (store.User, error) {
	r.findCalls++
	return store.User{}, store.ErrUserNotFound
}

func (*loginValidationRepository) CreateUser(
	context.Context,
	string,
	string,
	string,
) (store.User, error) {
	return store.User{}, errors.New("unexpected CreateUser call")
}

func (*loginValidationRepository) RotateSession(
	context.Context,
	string,
	[]byte,
	time.Time,
	string,
	string,
	[]byte,
	string,
	bool,
) (string, error) {
	return "", errors.New("unexpected RotateSession call")
}

func (r *loginValidationRepository) FindSession(
	context.Context,
	[]byte,
) (store.Session, error) {
	if r.findSessionErr != nil {
		return store.Session{}, r.findSessionErr
	}
	if r.session.ID != "" {
		return r.session, nil
	}
	return store.Session{}, store.ErrSessionNotFound
}

func (*loginValidationRepository) RevokeSession(context.Context, []byte) error {
	return nil
}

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

func TestLoginRejectsInvalidInputBeforeHashing(t *testing.T) {
	repository := &loginValidationRepository{}
	service, err := auth.NewService(
		repository,
		"01234567890123456789012345678901",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	validBody := `{"email":"student@example.com","password":"correct horse"}`
	for _, test := range []struct {
		name   string
		body   string
		status int
	}{
		{
			name:   "invalid email",
			body:   `{"email":"bad","password":"correct horse"}`,
			status: http.StatusBadRequest,
		},
		{
			name:   "short password",
			body:   `{"email":"student@example.com","password":"short"}`,
			status: http.StatusBadRequest,
		},
		{
			name:   "long password",
			body:   fmt.Sprintf(`{"email":"student@example.com","password":%q}`, strings.Repeat("x", 129)),
			status: http.StatusBadRequest,
		},
		{
			name:   "trailing json value",
			body:   validBody + `{}`,
			status: http.StatusBadRequest,
		},
		{
			name:   "oversized body",
			body:   strings.Repeat(" ", maxAuthRequestBody+1),
			status: http.StatusRequestEntityTooLarge,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(test.body))
			req.Header.Set("Origin", "http://localhost:5173")
			response := httptest.NewRecorder()
			handleLogin(response, req, service, false, NewRateLimiter(nil))
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
		})
	}
	if repository.findCalls != 0 {
		t.Fatalf("invalid requests reached password verification %d times", repository.findCalls)
	}
}

func TestSignupRateLimitResponseIncludesRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	limiter := NewRateLimiter(func() time.Time { return now })
	for attempt := 0; attempt < signupLimit; attempt++ {
		if decision := limiter.AllowSignup("203.0.113.8"); !decision.Allowed {
			t.Fatalf("setup signup attempt %d was limited", attempt)
		}
	}
	service, err := auth.NewService(
		&loginValidationRepository{},
		"01234567890123456789012345678901",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/auth/signup",
		strings.NewReader(`{"email":"student@example.com","password":"correct horse"}`),
	)
	request.RemoteAddr = "203.0.113.8:1234"
	response := httptest.NewRecorder()
	handleSignup(response, request, service, limiter)
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "3600" {
		t.Fatalf(
			"signup limit response = %d, Retry-After %q",
			response.Code,
			response.Header().Get("Retry-After"),
		)
	}
}

func TestMeReturnsServerErrorForSessionStoreFailure(t *testing.T) {
	repository := &loginValidationRepository{
		findSessionErr: errors.New("database unavailable"),
	}
	service, err := auth.NewService(
		repository,
		"01234567890123456789012345678901",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "token"})
	response := httptest.NewRecorder()
	handleMe(response, request, service, false)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
}

func TestMeClearsUnauthorizedSecureSessionCookie(t *testing.T) {
	service, err := auth.NewService(
		&loginValidationRepository{findSessionErr: store.ErrSessionNotFound},
		"01234567890123456789012345678901",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "expired-token"})
	response := httptest.NewRecorder()
	handleMe(response, request, service, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || cookies[0].MaxAge >= 0 {
		t.Fatalf("unauthorized response cookie = %+v, want secure expired cookie", cookies)
	}
}

func TestAdminAccessRequiresAdminRole(t *testing.T) {
	for _, test := range []struct {
		name   string
		cookie bool
		role   string
		status int
	}{
		{name: "anonymous", status: http.StatusUnauthorized},
		{name: "student", cookie: true, role: "student", status: http.StatusForbidden},
		{name: "admin", cookie: true, role: "admin", status: http.StatusNoContent},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &loginValidationRepository{}
			if test.cookie {
				repository.session = store.Session{
					ID:     "session-id",
					UserID: "user-id",
					Role:   test.role,
					Active: true,
				}
			}
			service, err := auth.NewService(
				repository,
				"01234567890123456789012345678901",
				nil,
			)
			if err != nil {
				t.Fatal(err)
			}
			handler := NewAuthRouter(nil, service, "http://localhost:5173", false, nil)
			request := httptest.NewRequest(http.MethodGet, "/api/admin/access", nil)
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "test-token"})
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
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
