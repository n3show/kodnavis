package http

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kodnavis/kodnavis/internal/auth"
)

const sessionCookie = "kodnavis_session"

func NewRouter(pool *pgxpool.Pool) http.Handler {
	return newRouter(pool, nil, "", false)
}

func NewAuthRouter(
	pool *pgxpool.Pool,
	service *auth.Service,
	appOrigin string,
	cookieSecure bool,
) http.Handler {
	return newRouter(pool, service, appOrigin, cookieSecure)
}

func newRouter(
	pool *pgxpool.Pool,
	service *auth.Service,
	appOrigin string,
	cookieSecure bool,
) http.Handler {
	router := chi.NewRouter()
	if service != nil {
		router.Use(originMiddleware(appOrigin))
	}
	router.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Get("/api/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			writeAPIError(w, http.StatusServiceUnavailable, "not_ready", "database unavailable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	if service != nil {
		router.Post("/api/auth/login", func(w http.ResponseWriter, r *http.Request) {
			handleLogin(w, r, service, cookieSecure)
		})
		router.Post("/api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
			handleLogout(w, r, service, cookieSecure)
		})
		router.Get("/api/auth/me", func(w http.ResponseWriter, r *http.Request) {
			handleMe(w, r, service)
		})
	}
	return router
}

func originMiddleware(expected string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead &&
				r.Method != http.MethodOptions && r.Header.Get("Origin") != expected {
				writeAPIError(w, http.StatusForbidden, "invalid_origin", "request origin is not allowed")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func handleLogin(
	w http.ResponseWriter,
	r *http.Request,
	service *auth.Service,
	cookieSecure bool,
) {
	var input loginRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input.Email == "" || input.Password == "" {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", "email and password are required")
		return
	}
	result, err := service.Login(
		r.Context(),
		input.Email,
		input.Password,
		clientIP(r),
		r.UserAgent(),
	)
	if err != nil {
		if errors.Is(err, auth.ErrHashCapacity) {
			w.Header().Set("Retry-After", "1")
			writeAPIError(w, http.StatusServiceUnavailable, "auth_busy", "authentication is busy")
			return
		}
		writeAPIError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}
	if oldCookie, err := r.Cookie(sessionCookie); err == nil && oldCookie.Value != "" {
		if err := service.Logout(r.Context(), oldCookie.Value); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "internal_error", "request failed")
			return
		}
	}
	setSessionCookie(w, result.Token, cookieSecure)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":      result.User,
		"csrfToken": service.CSRF(result.SessionID),
	})
}

func handleMe(w http.ResponseWriter, r *http.Request, service *auth.Service) {
	token, ok := readSessionCookie(r)
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	user, sessionID, err := service.Current(r.Context(), token)
	if err != nil {
		clearSessionCookie(w, false)
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":      user,
		"csrfToken": service.CSRF(sessionID),
	})
}

func handleLogout(
	w http.ResponseWriter,
	r *http.Request,
	service *auth.Service,
	cookieSecure bool,
) {
	token, ok := readSessionCookie(r)
	if !ok {
		clearSessionCookie(w, cookieSecure)
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	_, sessionID, err := service.Current(r.Context(), token)
	if err != nil {
		clearSessionCookie(w, cookieSecure)
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if !service.VerifyCSRF(sessionID, r.Header.Get("X-CSRF-Token")) {
		writeAPIError(w, http.StatusForbidden, "csrf_failed", "CSRF verification failed")
		return
	}
	if err := service.Logout(r.Context(), token); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "request failed")
		return
	}
	clearSessionCookie(w, cookieSecure)
	w.WriteHeader(http.StatusNoContent)
}

func readSessionCookie(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return cookie.Value, true
}

func setSessionCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func clientIP(r *http.Request) string {
	address := r.RemoteAddr
	if host, _, err := net.SplitHostPort(address); err == nil {
		return host
	}
	return strings.Trim(address, "[]")
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
