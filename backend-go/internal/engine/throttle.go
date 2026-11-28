package engine

import (
	"sync"
	"time"

	"myseat/internal/model"
)

// Clock abstracts time.Now for deterministic unit tests.
type Clock interface {
	Now() time.Time
}

// RealClock delegates to the system clock.
type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now()
}

// TokenBucket implements a lazy-refill token bucket rate limiter.
type TokenBucket struct {
	mu         sync.Mutex
	clock      Clock
	ratePerMin float64
	burst      float64
	tokens     float64
	lastRefill time.Time
}

// NewTokenBucket creates a token bucket initialized full at burst capacity.
func NewTokenBucket(clock Clock, ratePerMin, burst float64) *TokenBucket {
	if clock == nil {
		clock = RealClock{}
	}
	if ratePerMin <= 0 {
		ratePerMin = 18.0
	}
	if burst <= 0 {
		burst = 3.0
	}
	return &TokenBucket{
		clock:      clock,
		ratePerMin: ratePerMin,
		burst:      burst,
		tokens:     burst,
		lastRefill: clock.Now(),
	}
}

func (tb *TokenBucket) refillLocked(now time.Time) {
	if now.After(tb.lastRefill) {
		elapsedMin := now.Sub(tb.lastRefill).Minutes()
		tb.tokens = min(tb.burst, tb.tokens+elapsedMin*tb.ratePerMin)
		tb.lastRefill = now
	}
}

func (tb *TokenBucket) TryAcquire() bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.refillLocked(tb.clock.Now())
	if tb.tokens < 1.0 {
		return false
	}
	tb.tokens -= 1.0
	return true
}

func (tb *TokenBucket) TokensRemaining() float64 {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.refillLocked(tb.clock.Now())
	return tb.tokens
}

func (tb *TokenBucket) RateLimitPerMin() int {
	return int(tb.ratePerMin)
}

var throttleSteps = []float64{1.0, 1.5, 2.5, 4.0, 6.0}

const (
	cleanRecoveryWindow = 10 * time.Minute
	maxRecentStatuses   = 10
	maxCooldownDuration = 1 * time.Hour
)

// UniformThrottleController tracks anti-block backoff multipliers, cooldowns,
// and recent status telemetry for a single provider.
type UniformThrottleController struct {
	mu             sync.Mutex
	clock          Clock
	stepIdx        int
	cooldownUntil  time.Time
	cleanSince     time.Time
	lastHTTPStatus int
	lastSuccessMs  int64
	lastError      string
	recentStatuses []int
	tokenBucket    *TokenBucket
}

// NewUniformThrottleController constructs a controller for a provider.
func NewUniformThrottleController(clock Clock, bucket *TokenBucket) *UniformThrottleController {
	if clock == nil {
		clock = RealClock{}
	}
	return &UniformThrottleController{
		clock:       clock,
		tokenBucket: bucket,
	}
}

func (c *UniformThrottleController) CanPoll(now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cooldownUntil.IsZero() || !now.Before(c.cooldownUntil)
}

func (c *UniformThrottleController) RecordSuccess(now time.Time, status int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.lastHTTPStatus = status
	c.lastSuccessMs = now.UnixMilli()
	c.lastError = ""
	c.appendStatusLocked(status)

	if !c.cooldownUntil.IsZero() {
		c.cooldownUntil = time.Time{}
	}

	if c.cleanSince.IsZero() {
		c.cleanSince = now
		return
	}
	if now.Sub(c.cleanSince) >= cleanRecoveryWindow && c.stepIdx > 0 {
		c.stepIdx--
		c.cleanSince = now
	}
}

func (c *UniformThrottleController) RecordFailure(now time.Time, status int, retryAfter time.Duration, errMsg string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.lastHTTPStatus = status
	c.lastError = errMsg
	c.appendStatusLocked(status)

	if retryAfter > 0 {
		if retryAfter > maxCooldownDuration {
			retryAfter = maxCooldownDuration
		}
		until := now.Add(retryAfter)
		if until.After(c.cooldownUntil) {
			c.cooldownUntil = until
		}
	}

	if status == 429 || status == 403 || status == 503 || status == 0 {
		if c.stepIdx < len(throttleSteps)-1 {
			c.stepIdx++
		}
		c.cleanSince = time.Time{}
	}
}

func (c *UniformThrottleController) Multiplier() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return throttleSteps[c.stepIdx]
}

func (c *UniformThrottleController) Health(provider string, hasCookie bool) model.ProviderHealthDTO {
	c.mu.Lock()
	now := c.clock.Now()
	var cooldownMs int64
	if !c.cooldownUntil.IsZero() && now.Before(c.cooldownUntil) {
		cooldownMs = c.cooldownUntil.UnixMilli()
	}
	statuses := make([]int, len(c.recentStatuses))
	copy(statuses, c.recentStatuses)

	dto := model.ProviderHealthDTO{
		Provider:           provider,
		ThrottleMultiplier: throttleSteps[c.stepIdx],
		CooldownUntilMs:    cooldownMs,
		LastHTTPStatus:     c.lastHTTPStatus,
		LastSuccessMs:      c.lastSuccessMs,
		LastError:          c.lastError,
		HasCookieOverride:  hasCookie,
		RecentStatuses:     statuses,
	}
	bucket := c.tokenBucket
	c.mu.Unlock()

	if bucket != nil {
		dto.TokensRemaining = bucket.TokensRemaining()
		dto.RateLimitPerMin = bucket.RateLimitPerMin()
	}
	return dto
}

func (c *UniformThrottleController) appendStatusLocked(status int) {
	c.recentStatuses = append(c.recentStatuses, status)
	if len(c.recentStatuses) > maxRecentStatuses {
		c.recentStatuses = c.recentStatuses[len(c.recentStatuses)-maxRecentStatuses:]
	}
}
