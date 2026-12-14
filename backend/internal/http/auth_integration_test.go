package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kodnavis/kodnavis/internal/auth"
	"github.com/kodnavis/kodnavis/internal/store"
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
	if _, err := service.SeedAdmin(ctx, email, "correct horse battery staple"); err != nil {
		t.Fatalf("seed test user: %v", err)
	}
	server := httptest.NewServer(NewAuthRouter(pool, service, origin, false))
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

	meRequest, _ := http.NewRequest(http.MethodGet, server.URL+"/api/auth/me", nil)
	meRequest.AddCookie(cookies[0])
	meResponse, err := http.DefaultClient.Do(meRequest)
	if err != nil {
		t.Fatalf("me request: %v", err)
	}
	meResponse.Body.Close()
	if meResponse.StatusCode != http.StatusOK {
		t.Fatalf("me status = %d, want %d", meResponse.StatusCode, http.StatusOK)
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
