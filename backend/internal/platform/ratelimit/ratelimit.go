package ratelimit

import (
	"net/netip"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const maxTracked = 100_000

type Limiter struct {
	mu        sync.Mutex
	perSecond rate.Limit
	burst     int
	tracked   map[string]*rate.Limiter
	overflow  *rate.Limiter
	swept     time.Time
}

func New(perSecond float64, burst int) *Limiter {
	limit := rate.Limit(perSecond)
	return &Limiter{perSecond: limit, burst: burst, tracked: map[string]*rate.Limiter{}, overflow: rate.NewLimiter(limit, burst)}
}

func (l *Limiter) Allow(key string, now time.Time) (retryAfter time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	limiter, found := l.tracked[key]
	if !found && len(l.tracked) < maxTracked {
		limiter = rate.NewLimiter(l.perSecond, l.burst)
		l.tracked[key] = limiter
	} else if !found {
		limiter = l.overflow
	}
	reservation := limiter.ReserveN(now, 1)
	if delay := reservation.DelayFrom(now); delay > 0 {
		reservation.CancelAt(now)
		return delay, false
	}
	return 0, true
}

func (l *Limiter) sweep(now time.Time) {
	pause := time.Minute
	if len(l.tracked) >= maxTracked {
		pause = time.Second
	}
	if now.Sub(l.swept) < pause {
		return
	}
	l.swept = now
	for key, limiter := range l.tracked {
		if limiter.TokensAt(now) >= float64(l.burst) {
			delete(l.tracked, key)
		}
	}
}

func ClientKey(ip netip.Addr) string {
	ip = ip.Unmap()
	if ip.Is6() {
		if prefix, err := ip.Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return ip.String()
}
