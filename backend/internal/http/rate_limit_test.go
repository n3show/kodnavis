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

func TestRateLimiterPreservesActiveBucketsAndEvictsExpiredBuckets(t *testing.T) {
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
	now = now.Add(signupWindow / 2)
	if decision := limiter.AllowSignup("192.0.2.2"); !decision.Allowed {
		t.Fatalf("second IP unexpectedly limited: %+v", decision)
	}
	if decision := limiter.AllowSignup("192.0.2.3"); decision.Allowed ||
		decision.RetryAfter != signupWindow/2 {
		t.Fatalf("full active bucket map decision = %+v", decision)
	}
	if decision := limiter.AllowSignup("192.0.2.1"); decision.Allowed {
		t.Fatal("active bucket was evicted and reset under key churn")
	}

	now = now.Add(signupWindow / 2)
	if decision := limiter.AllowSignup("192.0.2.3"); !decision.Allowed {
		t.Fatalf("new key was not admitted after an expired bucket was evicted: %+v", decision)
	}
	for attempt := 1; attempt < signupLimit; attempt++ {
		if decision := limiter.AllowSignup("192.0.2.2"); !decision.Allowed {
			t.Fatalf("active second bucket reset at attempt %d: %+v", attempt, decision)
		}
	}
	if decision := limiter.AllowSignup("192.0.2.2"); decision.Allowed {
		t.Fatal("active second bucket was evicted when an expired bucket could be reused")
	}
}

func TestRateLimiterGrowsBoundedEmailDelayWhenMapIsFull(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	limiter := NewRateLimiter(func() time.Time { return now })
	limiter.capacity = 1
	if decision := limiter.AllowSignup("192.0.2.1"); !decision.Allowed {
		t.Fatalf("failed to seed full limiter map: %+v", decision)
	}
	maxSteps := int(loginEmailDelayMax / loginEmailDelayStep)
	for attempt := 1; attempt <= maxSteps+2; attempt++ {
		decision := limiter.AllowLogin(
			"192.0.2.2",
			"student"+strconv.Itoa(attempt)+"@example.com",
		)
		wantDelay := time.Duration(attempt) * loginEmailDelayStep
		if wantDelay > loginEmailDelayMax {
			wantDelay = loginEmailDelayMax
		}
		if decision.Delay != wantDelay {
			t.Fatalf("attempt %d delay = %s, want %s", attempt, decision.Delay, wantDelay)
		}
	}
	now = now.Add(loginEmailWindow)
	decision := limiter.AllowLogin("192.0.2.2", "another@example.com")
	if decision.Delay != loginEmailDelayStep {
		t.Fatalf("overflow delay after window reset = %s, want %s", decision.Delay, loginEmailDelayStep)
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

func TestClientIPNormalizesIPv4MappedIPv6(t *testing.T) {
	request := httptest.NewRequest("POST", "/api/auth/login", nil)
	request.RemoteAddr = "[::ffff:203.0.113.12]:49210"
	if got := clientIP(request); got != "203.0.113.12" {
		t.Fatalf("clientIP() = %q, want normalized IPv4 address", got)
	}
}
