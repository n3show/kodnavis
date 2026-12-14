package http

import (
	"container/list"
	"sync"
	"time"

	"github.com/kodnavis/kodnavis/internal/auth"
)

const (
	maxRateLimitBuckets = 16_384
	signupLimit         = 10
	signupWindow        = time.Hour
	loginIPLimit        = 30
	loginIPWindow       = time.Minute
	loginPairLimit      = 5
	loginPairWindow     = 15 * time.Minute
	loginEmailThreshold = 20
	loginEmailWindow    = time.Minute
	loginEmailDelayStep = 250 * time.Millisecond
	loginEmailDelayMax  = 2 * time.Second
)

type RateLimitDecision struct {
	Allowed    bool
	RetryAfter time.Duration
	Delay      time.Duration
}

type rateLimitBucket struct {
	key        string
	count      int
	window     time.Duration
	windowFrom time.Time
	lastUsed   time.Time
}

type RateLimiter struct {
	mu            sync.Mutex
	entries       map[string]*list.Element
	lru           *list.List
	now           func() time.Time
	capacity      int
	overflowEmail rateLimitBucket
}

func NewRateLimiter(now func() time.Time) *RateLimiter {
	if now == nil {
		now = time.Now
	}
	return &RateLimiter{
		entries:  make(map[string]*list.Element),
		lru:      list.New(),
		now:      now,
		capacity: maxRateLimitBuckets,
	}
}

func (l *RateLimiter) AllowSignup(ip string) RateLimitDecision {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	allowed, retryAfter := l.takeLocked(
		"signup/ip/"+ip,
		signupLimit,
		signupWindow,
		now,
	)
	return RateLimitDecision{Allowed: allowed, RetryAfter: retryAfter}
}

func (l *RateLimiter) AllowLogin(ip, email string) RateLimitDecision {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	ipAllowed, ipRetry := l.takeLocked("login/ip/"+ip, loginIPLimit, loginIPWindow, now)
	pairKey := "login/pair/" + ip + "\x00" + auth.NormalizeEmail(email)
	pairAllowed, pairRetry := l.takeLocked(pairKey, loginPairLimit, loginPairWindow, now)
	emailCount, emailTracked := l.incrementLocked(
		"login/email/"+auth.NormalizeEmail(email),
		loginEmailThreshold+int(loginEmailDelayMax/loginEmailDelayStep),
		loginEmailWindow,
		now,
	)

	decision := RateLimitDecision{Allowed: ipAllowed && pairAllowed}
	if !decision.Allowed {
		decision.RetryAfter = maxDuration(ipRetry, pairRetry)
	}
	if emailCount > loginEmailThreshold {
		extra := emailCount - loginEmailThreshold
		decision.Delay = time.Duration(extra) * loginEmailDelayStep
		if decision.Delay > loginEmailDelayMax {
			decision.Delay = loginEmailDelayMax
		}
	}
	if !emailTracked {
		fallbackCount := l.incrementOverflowEmailLocked(now)
		decision.Delay = time.Duration(fallbackCount) * loginEmailDelayStep
	}
	return decision
}

func (l *RateLimiter) incrementOverflowEmailLocked(now time.Time) int {
	bucket := &l.overflowEmail
	if bucket.window == 0 {
		bucket.window = loginEmailWindow
		bucket.windowFrom = now
	}
	resetRateBucket(bucket, loginEmailWindow, now)
	maxCount := int(loginEmailDelayMax / loginEmailDelayStep)
	if bucket.count < maxCount {
		bucket.count++
	}
	return bucket.count
}

func (l *RateLimiter) takeLocked(
	key string,
	limit int,
	window time.Duration,
	now time.Time,
) (bool, time.Duration) {
	bucket, capacityRetry := l.getLocked(key, window, now)
	if bucket == nil {
		return false, capacityRetry
	}
	resetRateBucket(bucket, window, now)
	if bucket.count < limit {
		bucket.count++
		return true, 0
	}
	if bucket.count == limit {
		bucket.count++
	}
	return false, bucket.windowFrom.Add(window).Sub(now)
}

func (l *RateLimiter) incrementLocked(
	key string,
	maxCount int,
	window time.Duration,
	now time.Time,
) (int, bool) {
	bucket, _ := l.getLocked(key, window, now)
	if bucket == nil {
		return 0, false
	}
	resetRateBucket(bucket, window, now)
	if bucket.count < maxCount {
		bucket.count++
	}
	return bucket.count, true
}

func (l *RateLimiter) getLocked(
	key string,
	window time.Duration,
	now time.Time,
) (*rateLimitBucket, time.Duration) {
	if element, ok := l.entries[key]; ok {
		bucket := element.Value.(*rateLimitBucket)
		bucket.lastUsed = now
		l.lru.MoveToFront(element)
		return bucket, 0
	}
	if len(l.entries) >= l.capacity {
		var retryAfter time.Duration
		for element := l.lru.Back(); element != nil; {
			previous := element.Prev()
			bucket := element.Value.(*rateLimitBucket)
			if bucketExpired(bucket, now) {
				delete(l.entries, bucket.key)
				l.lru.Remove(element)
				element = nil
				break
			}
			remaining := bucket.windowFrom.Add(bucket.window).Sub(now)
			if retryAfter == 0 || remaining < retryAfter {
				retryAfter = remaining
			}
			element = previous
		}
		if len(l.entries) >= l.capacity {
			return nil, retryAfter
		}
	}
	bucket := &rateLimitBucket{
		key:        key,
		window:     window,
		windowFrom: now,
		lastUsed:   now,
	}
	l.entries[key] = l.lru.PushFront(bucket)
	return bucket, 0
}

func bucketExpired(bucket *rateLimitBucket, now time.Time) bool {
	return now.Before(bucket.windowFrom) || now.Sub(bucket.windowFrom) >= bucket.window
}

func resetRateBucket(bucket *rateLimitBucket, window time.Duration, now time.Time) {
	if now.Before(bucket.windowFrom) || now.Sub(bucket.windowFrom) >= window {
		bucket.count = 0
		bucket.windowFrom = now
	}
}

func maxDuration(first, second time.Duration) time.Duration {
	if first > second {
		return first
	}
	return second
}
