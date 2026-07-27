package circuit

import "sync"

const (
	ReasonCaptcha          = "captcha"
	ReasonRateLimit        = "rate_limit"
	ReasonLoginRequired    = "login_required"
	ReasonSelectorMissing  = "selector_missing"
	ReasonConsecutiveFailures = "consecutive_failures"
)

type Breaker struct {
	mu                  sync.RWMutex
	open                bool
	reason              string
	consecutiveFailures int
}

func NewBreaker() *Breaker {
	return &Breaker{}
}

func (b *Breaker) Open(reason string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open = true
	b.reason = reason
}

func (b *Breaker) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open = false
	b.reason = ""
	b.consecutiveFailures = 0
}

func (b *Breaker) IsOpen() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.open
}

func (b *Breaker) Reason() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.reason
}

func (b *Breaker) RecordFailure(consecutiveLimit int) (opened bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.open {
		return true
	}
	b.consecutiveFailures++
	if b.consecutiveFailures >= consecutiveLimit {
		b.open = true
		b.reason = ReasonConsecutiveFailures
		return true
	}
	return false
}

func (b *Breaker) RecordSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.consecutiveFailures = 0
}
