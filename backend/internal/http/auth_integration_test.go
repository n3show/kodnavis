package http

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kodnavis/kodnavis/internal/auth"
	"github.com/kodnavis/kodnavis/internal/store"
	"golang.org/x/crypto/argon2"
)

func TestAuthLoginMeLogoutAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL not set; requires real PostgreSQL and migrations")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}
	defer pool.Close()
	const origin = "http://localhost:5173"
	service, err := auth.NewService(
		store.NewAuthRepository(pool),
		"01234567890123456789012345678901",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	email := "auth-test-" + time.Now().Format("20060102150405.000000000") + "@example.com"
	seededUser, err := service.SeedAdmin(ctx, email, "correct horse battery staple")
	if err != nil {
		t.Fatalf("seed test user: %v", err)
	}
	server := httptest.NewServer(NewAuthRouter(pool, service, origin, false, NewRateLimiter(nil)))
	defer server.Close()

	loginBody, _ := json.Marshal(map[string]string{
		"email":    email,
		"password": "correct horse battery staple",
	})
	loginRequest, _ := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/auth/login",
		bytes.NewReader(loginBody),
	)
	loginRequest.Header.Set("Origin", origin)
	loginResponse, err := http.DefaultClient.Do(loginRequest)
	if err != nil {
		t.Fatalf("login request: %v", err)
	}
	defer loginResponse.Body.Close()
	if loginResponse.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginResponse.StatusCode, http.StatusOK)
	}
	var loginResult struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.NewDecoder(loginResponse.Body).Decode(&loginResult); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	cookies := loginResponse.Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected session cookies: %+v", cookies)
	}
	previousCookie := cookies[0]
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte("correct horse battery staple"), salt, 1, 8*1024, 1, 32)
	legacyHash := fmt.Sprintf(
		"$argon2id$v=19$m=8192,t=1,p=1$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
	if err := store.NewAuthRepository(pool).UpdatePassword(
		ctx,
		seededUser.ID,
		legacyHash,
	); err != nil {
		t.Fatalf("set legacy password hash: %v", err)
	}
	rotateRequest, _ := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/auth/login",
		bytes.NewReader(loginBody),
	)
	rotateRequest.Header.Set("Origin", origin)
	rotateRequest.AddCookie(previousCookie)
	rotateResponse, err := http.DefaultClient.Do(rotateRequest)
	if err != nil {
		t.Fatalf("session rotation request: %v", err)
	}
	defer rotateResponse.Body.Close()
	if rotateResponse.StatusCode != http.StatusOK {
		t.Fatalf("rotation status = %d, want %d", rotateResponse.StatusCode, http.StatusOK)
	}
	if err := json.NewDecoder(rotateResponse.Body).Decode(&loginResult); err != nil {
		t.Fatalf("decode rotated login response: %v", err)
	}
	cookies = rotateResponse.Cookies()
	if len(cookies) != 1 || cookies[0].Value == previousCookie.Value {
		t.Fatalf("session token was not rotated: %+v", cookies)
	}
	oldSessionRequest, _ := http.NewRequest(http.MethodGet, server.URL+"/api/auth/me", nil)
	oldSessionRequest.AddCookie(previousCookie)
	oldSessionResponse, err := http.DefaultClient.Do(oldSessionRequest)
	if err != nil {
		t.Fatalf("old session request: %v", err)
	}
	oldSessionResponse.Body.Close()
	if oldSessionResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf(
			"old session status = %d, want %d",
			oldSessionResponse.StatusCode,
			http.StatusUnauthorized,
		)
	}
	otherEmail := "auth-test-other-" + time.Now().Format("20060102150405.000000000") + "@example.com"
	if _, err := service.SeedAdmin(ctx, otherEmail, "correct horse battery staple"); err != nil {
		t.Fatalf("seed second test user: %v", err)
	}
	otherLoginBody, _ := json.Marshal(map[string]string{
		"email":    otherEmail,
		"password": "correct horse battery staple",
	})
	crossAccountRequest, _ := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/auth/login",
		bytes.NewReader(otherLoginBody),
	)
	crossAccountRequest.Header.Set("Origin", origin)
	crossAccountRequest.AddCookie(cookies[0])
	crossAccountResponse, err := http.DefaultClient.Do(crossAccountRequest)
	if err != nil {
		t.Fatalf("cross-account login request: %v", err)
	}
	crossAccountResponse.Body.Close()
	if crossAccountResponse.StatusCode != http.StatusOK {
		t.Fatalf(
			"cross-account login status = %d, want %d",
			crossAccountResponse.StatusCode,
			http.StatusOK,
		)
	}

	meRequest, _ := http.NewRequest(http.MethodGet, server.URL+"/api/auth/me", nil)
	meRequest.AddCookie(cookies[0])
	meResponse, err := http.DefaultClient.Do(meRequest)
	if err != nil {
		t.Fatalf("me request: %v", err)
	}
	meResponse.Body.Close()
	if meResponse.StatusCode != http.StatusOK {
		t.Fatalf(
			"account A session after B login status = %d, want %d",
			meResponse.StatusCode,
			http.StatusOK,
		)
	}

	logoutRequest, _ := http.NewRequest(http.MethodPost, server.URL+"/api/auth/logout", nil)
	invalidLogout, _ := http.NewRequest(http.MethodPost, server.URL+"/api/auth/logout", nil)
	invalidLogout.Header.Set("Origin", origin)
	invalidLogout.Header.Set("X-CSRF-Token", "invalid")
	invalidLogout.AddCookie(cookies[0])
	invalidResponse, err := http.DefaultClient.Do(invalidLogout)
	if err != nil {
		t.Fatalf("invalid-CSRF logout request: %v", err)
	}
	invalidResponse.Body.Close()
	if invalidResponse.StatusCode != http.StatusForbidden {
		t.Fatalf("invalid-CSRF status = %d, want %d", invalidResponse.StatusCode, http.StatusForbidden)
	}

	logoutRequest.Header.Set("Origin", origin)
	logoutRequest.Header.Set("X-CSRF-Token", loginResult.CSRFToken)
	logoutRequest.AddCookie(cookies[0])
	logoutResponse, err := http.DefaultClient.Do(logoutRequest)
	if err != nil {
		t.Fatalf("logout request: %v", err)
	}
	logoutResponse.Body.Close()
	if logoutResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status = %d, want %d", logoutResponse.StatusCode, http.StatusNoContent)
	}

	meAgain, _ := http.NewRequest(http.MethodGet, server.URL+"/api/auth/me", nil)
	meAgain.AddCookie(cookies[0])
	finalResponse, err := http.DefaultClient.Do(meAgain)
	if err != nil {
		t.Fatalf("post-logout me request: %v", err)
	}
	finalResponse.Body.Close()
	if finalResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("post-logout status = %d, want %d", finalResponse.StatusCode, http.StatusUnauthorized)
	}
}

func TestSignupConcurrentDuplicateAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL not set; requires real PostgreSQL and migrations")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}
	defer pool.Close()
	const origin = "http://localhost:5173"
	service, err := auth.NewService(
		store.NewAuthRepository(pool),
		"01234567890123456789012345678901",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewAuthRouter(pool, service, origin, false, NewRateLimiter(nil)))
	defer server.Close()
	email := "signup-race-" + time.Now().Format("20060102150405.000000000") + "@example.com"
	body, err := json.Marshal(map[string]string{
		"email":    email,
		"password": "correct horse battery staple",
	})
	if err != nil {
		t.Fatal(err)
	}
	type signupResult struct {
		status    int
		setCookie bool
		err       error
	}
	results := make(chan signupResult, 2)
	for range 2 {
		go func() {
			request, err := http.NewRequestWithContext(
				ctx,
				http.MethodPost,
				server.URL+"/api/auth/signup",
				bytes.NewReader(body),
			)
			if err != nil {
				results <- signupResult{err: err}
				return
			}
			request.Header.Set("Origin", origin)
			request.Header.Set("Content-Type", "application/json")
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				results <- signupResult{err: err}
				return
			}
			response.Body.Close()
			results <- signupResult{
				status:    response.StatusCode,
				setCookie: response.Header.Get("Set-Cookie") != "",
			}
		}()
	}
	got := make([]signupResult, 0, 2)
	for range 2 {
		result := <-results
		if result.err != nil {
			t.Fatalf("signup request failed: %v", result.err)
		}
		got = append(got, result)
	}
	if (got[0].status != http.StatusCreated || got[1].status != http.StatusConflict) &&
		(got[1].status != http.StatusCreated || got[0].status != http.StatusConflict) {
		t.Fatalf("concurrent signup statuses = %v, want one 201 and one 409", got)
	}
	for _, result := range got {
		if result.status == http.StatusCreated && result.setCookie {
			t.Fatal("signup created a session cookie; signup must not log the user in")
		}
	}
}

func TestAdminAccessRBACAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL not set; requires real PostgreSQL and migrations")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}
	defer pool.Close()
	const origin = "http://localhost:5173"
	service, err := auth.NewService(
		store.NewAuthRepository(pool),
		"01234567890123456789012345678901",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	suffix := time.Now().Format("20060102150405.000000000")
	studentEmail := "admin-rbac-student-" + suffix + "@example.com"
	adminEmail := "admin-rbac-admin-" + suffix + "@example.com"
	const password = "correct horse battery staple"
	if _, err := service.Signup(ctx, studentEmail, password); err != nil {
		t.Fatalf("create test student: %v", err)
	}
	if _, err := service.SeedAdmin(ctx, adminEmail, password); err != nil {
		t.Fatalf("create test admin: %v", err)
	}
	server := httptest.NewServer(NewAuthRouter(pool, service, origin, false, NewRateLimiter(nil)))
	defer server.Close()

	checkAdminAccess := func(cookie *http.Cookie) int {
		t.Helper()
		request, err := http.NewRequest(http.MethodGet, server.URL+"/api/admin/access", nil)
		if err != nil {
			t.Fatalf("create admin access request: %v", err)
		}
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("admin access request: %v", err)
		}
		response.Body.Close()
		return response.StatusCode
	}
	if got := checkAdminAccess(nil); got != http.StatusUnauthorized {
		t.Fatalf("anonymous admin access status = %d, want %d", got, http.StatusUnauthorized)
	}

	loginCookie := func(email string) *http.Cookie {
		t.Helper()
		body, err := json.Marshal(map[string]string{"email": email, "password": password})
		if err != nil {
			t.Fatalf("marshal login request: %v", err)
		}
		request, err := http.NewRequest(
			http.MethodPost,
			server.URL+"/api/auth/login",
			bytes.NewReader(body),
		)
		if err != nil {
			t.Fatalf("create login request: %v", err)
		}
		request.Header.Set("Origin", origin)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("login request: %v", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("login status = %d, want %d", response.StatusCode, http.StatusOK)
		}
		cookies := response.Cookies()
		if len(cookies) != 1 {
			t.Fatalf("login cookies = %d, want one", len(cookies))
		}
		return cookies[0]
	}
	if got := checkAdminAccess(loginCookie(studentEmail)); got != http.StatusForbidden {
		t.Fatalf("student admin access status = %d, want %d", got, http.StatusForbidden)
	}
	if got := checkAdminAccess(loginCookie(adminEmail)); got != http.StatusNoContent {
		t.Fatalf("admin access status = %d, want %d", got, http.StatusNoContent)
	}
}
