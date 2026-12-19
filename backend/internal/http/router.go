package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kodnavis/kodnavis/internal/auth"
)

const sessionCookie = "kodnavis_session"

const maxAuthRequestBody = 1 << 20

var errRequestBodyTooLarge = errors.New("request body too large")

func NewRouter(pool *pgxpool.Pool) http.Handler {
	return newRouter(pool, nil, "", false, nil)
}

func NewAuthRouter(
	pool *pgxpool.Pool,
	service *auth.Service,
	appOrigin string,
	cookieSecure bool,
	limiter *RateLimiter,
) http.Handler {
	return newRouter(pool, service, appOrigin, cookieSecure, limiter)
}

func newRouter(
	pool *pgxpool.Pool,
	service *auth.Service,
	appOrigin string,
	cookieSecure bool,
	limiter *RateLimiter,
) http.Handler {
	router := chi.NewRouter()
	if service != nil {
		if limiter == nil {
			limiter = NewRateLimiter(nil)
		}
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
		router.Post("/api/auth/signup", func(w http.ResponseWriter, r *http.Request) {
			handleSignup(w, r, service, limiter)
		})
		router.Post("/api/auth/login", func(w http.ResponseWriter, r *http.Request) {
			handleLogin(w, r, service, cookieSecure, limiter)
		})
		router.Post("/api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
			handleLogout(w, r, service, cookieSecure)
		})
		router.Get("/api/auth/me", func(w http.ResponseWriter, r *http.Request) {
			handleMe(w, r, service, cookieSecure)
		})
		router.With(requireRole(service, "admin", cookieSecure)).Get(
			"/api/admin/access",
			func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			},
		)
	}
	return router
}

func requireRole(
	service *auth.Service,
	requiredRole string,
	cookieSecure bool,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := readSessionCookie(r)
			if !ok {
				writeAPIError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
				return
			}
			user, _, err := service.Current(r.Context(), token)
			if err != nil {
				if errors.Is(err, auth.ErrUnauthorized) {
					clearSessionCookie(w, cookieSecure)
				}
				writeCurrentSessionError(w, err)
				return
			}
			if err := service.AuthorizeRole(user, requiredRole); err != nil {
				writeAPIError(w, http.StatusForbidden, "forbidden", "role is not allowed")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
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
	limiter *RateLimiter,
) {
	var input loginRequest
	if err := decodeJSONBody(w, r, &input); err != nil {
		writeBodyError(w, err)
		return
	}
	if !validAuthEmail(input.Email) || !validPassword(input.Password) {
		writeAPIError(
			w,
			http.StatusBadRequest,
			"invalid_request",
			"email or password has an invalid length or format",
		)
		return
	}
	decision := limiter.AllowLogin(clientIP(r), input.Email)
	if !decision.Allowed {
		writeRateLimitError(w, decision.RetryAfter)
		return
	}
	if !waitForRateLimitDelay(r.Context(), decision.Delay) {
		return
	}
	previousToken, _ := readSessionCookie(r)
	result, err := service.Login(
		r.Context(),
		input.Email,
		input.Password,
		clientIP(r),
		r.UserAgent(),
		previousToken,
	)
	if err != nil {
		if errors.Is(err, auth.ErrHashCapacity) {
			w.Header().Set("Retry-After", "1")
			writeAPIError(w, http.StatusServiceUnavailable, "auth_busy", "authentication is busy")
			return
		}
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeAPIError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "request failed")
		return
	}
	setSessionCookie(w, result.Token, cookieSecure)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":      result.User,
		"csrfToken": service.CSRF(result.SessionID),
	})
}

func handleSignup(
	w http.ResponseWriter,
	r *http.Request,
	service *auth.Service,
	limiter *RateLimiter,
) {
	var input loginRequest
	if err := decodeJSONBody(w, r, &input); err != nil {
		writeBodyError(w, err)
		return
	}
	if !validAuthEmail(input.Email) || !validPassword(input.Password) {
		writeAPIError(
			w,
			http.StatusBadRequest,
			"invalid_request",
			"email or password has an invalid length or format",
		)
		return
	}
	decision := limiter.AllowSignup(clientIP(r))
	if !decision.Allowed {
		writeRateLimitError(w, decision.RetryAfter)
		return
	}
	user, err := service.Signup(r.Context(), input.Email, input.Password)
	if err != nil {
		if errors.Is(err, auth.ErrEmailAlreadyExists) {
			writeAPIError(
				w,
				http.StatusConflict,
				"email_exists",
				"an account with this email already exists",
			)
			return
		}
		if errors.Is(err, auth.ErrHashCapacity) {
			w.Header().Set("Retry-After", "1")
			writeAPIError(w, http.StatusServiceUnavailable, "auth_busy", "authentication is busy")
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "request failed")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": user})
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthRequestBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			return errRequestBodyTooLarge
		}
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			return errRequestBodyTooLarge
		}
		return errors.New("request contains trailing JSON")
	}
	return nil
}

func writeBodyError(w http.ResponseWriter, err error) {
	if errors.Is(err, errRequestBodyTooLarge) {
		writeAPIError(
			w,
			http.StatusRequestEntityTooLarge,
			"request_too_large",
			"request body is too large",
		)
		return
	}
	writeAPIError(w, http.StatusBadRequest, "invalid_request", "invalid request body")
}

func waitForRateLimitDelay(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func writeRateLimitError(w http.ResponseWriter, retryAfter time.Duration) {
	seconds := int((retryAfter + time.Second - 1) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeAPIError(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
}

func handleMe(w http.ResponseWriter, r *http.Request, service *auth.Service, cookieSecure bool) {
	token, ok := readSessionCookie(r)
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	user, sessionID, err := service.Current(r.Context(), token)
	if err != nil {
		if errors.Is(err, auth.ErrUnauthorized) {
			clearSessionCookie(w, cookieSecure)
		}
		writeCurrentSessionError(w, err)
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
		if errors.Is(err, auth.ErrUnauthorized) {
			clearSessionCookie(w, cookieSecure)
		}
		writeCurrentSessionError(w, err)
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

func validAuthEmail(email string) bool {
	value := auth.NormalizeEmail(email)
	if len(value) < 3 || len(value) > 254 {
		return false
	}
	parsed, err := mail.ParseAddress(value)
	return err == nil && parsed.Address == value
}

func validPassword(password string) bool {
	return len(password) >= 12 && len(password) <= 128
}

func writeCurrentSessionError(w http.ResponseWriter, err error) {
	if errors.Is(err, auth.ErrUnauthorized) {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	writeAPIError(w, http.StatusInternalServerError, "internal_error", "request failed")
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
		address = host
	} else {
		address = strings.Trim(address, "[]")
	}
	parsed, err := netip.ParseAddr(address)
	if err != nil {
		return address
	}
	return parsed.Unmap().String()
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
