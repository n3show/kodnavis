package http

import (
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestRateLimiterAppliesHardAndSoftLoginLimits(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	limiter := NewRateLimiter(func() time.Time { return now })
	for attempt := 1; attempt <= loginPairLimit; attempt++ {
		decision := limiter.AllowLogin("192.0.2.10", "student@example.com")
		if !decision.Allowed {
			t.Fatalf("login attempt %d unexpectedly limited", attempt)
		}
	}
	blocked := limiter.AllowLogin("192.0.2.10", "student@example.com")
	if blocked.Allowed || blocked.RetryAfter != loginPairWindow {
		t.Fatalf("pair limit decision = %+v", blocked)
	}

	softLimiter := NewRateLimiter(func() time.Time { return now })
	for attempt := 1; attempt <= loginEmailThreshold+1; attempt++ {
		ip := "192.0.2." + strconv.Itoa(attempt)
		decision := softLimiter.AllowLogin(ip, "same@example.com")
		if !decision.Allowed {
			t.Fatalf("email shaping blocked login attempt %d", attempt)
		}
		if attempt == loginEmailThreshold+1 && decision.Delay != loginEmailDelayStep {
			t.Fatalf("email shaping delay = %s, want %s", decision.Delay, loginEmailDelayStep)
		}
	}
}

func TestRateLimiterResetsWindowsAndEvictsLeastRecentlyUsed(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	limiter := NewRateLimiter(func() time.Time { return now })
	limiter.capacity = 2
	for attempt := 0; attempt < signupLimit; attempt++ {
		if decision := limiter.AllowSignup("192.0.2.1"); !decision.Allowed {
			t.Fatalf("signup attempt %d unexpectedly limited", attempt)
		}
	}
	if decision := limiter.AllowSignup("192.0.2.1"); decision.Allowed {
		t.Fatal("signup limit did not block the next attempt")
	}
	if decision := limiter.AllowSignup("192.0.2.2"); !decision.Allowed {
		t.Fatalf("second IP unexpectedly limited: %+v", decision)
	}
	if decision := limiter.AllowSignup("192.0.2.3"); !decision.Allowed {
		t.Fatalf("new key rejected when bucket map was full: %+v", decision)
	}
	if decision := limiter.AllowSignup("192.0.2.1"); !decision.Allowed {
		t.Fatalf("evicted old bucket was not re-admitted: %+v", decision)
	}

	now = now.Add(signupWindow)
	if decision := limiter.AllowSignup("192.0.2.3"); !decision.Allowed {
		t.Fatalf("bucket did not reset after its window: %+v", decision)
	}
}

func TestClientIPIgnoresForwardedHeaders(t *testing.T) {
	request := httptest.NewRequest("POST", "/api/auth/login", nil)
	request.RemoteAddr = "203.0.113.12:49210"
	request.Header.Set("X-Forwarded-For", "198.51.100.55")
	if got := clientIP(request); got != "203.0.113.12" {
		t.Fatalf("clientIP() = %q, want socket peer IP", got)
	}
}
