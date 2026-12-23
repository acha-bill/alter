package httpx

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Rate allows Count requests per Per, all of which may arrive at once. The zero
// value means no limit.
type Rate struct {
	Count int
	Per   time.Duration
}

// Limit adds a tighter limit to one route, counted per signed-in member.
//
//	r.Handle("POST /v1/reports", httpx.Limit(httpx.Rate{Count: 10, Per: time.Hour}, httpx.Handle(s.create)))
//
// Counts live in this process. They slow abuse; plan allowances belong in the database.
func Limit(limit Rate, h http.Handler) http.Handler {
	l := newLimiter(limit)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l.allow(w, r, stateOf(r.Context()).caller) {
			h.ServeHTTP(w, r)
		}
	})
}

type limiter struct {
	rate    Rate
	mu      sync.Mutex
	buckets map[string]*bucket
	swept   time.Time
}

type bucket struct {
	*rate.Limiter
	used time.Time
}

func newLimiter(r Rate) *limiter {
	return &limiter{rate: r, buckets: map[string]*bucket{}, swept: time.Now()}
}

// allow writes the 429 response itself when the caller must wait.
func (l *limiter) allow(w http.ResponseWriter, r *http.Request, key string) bool {
	if l.rate.Count == 0 {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	if now.Sub(l.swept) > l.rate.Per {
		for k, b := range l.buckets {
			if now.Sub(b.used) > l.rate.Per { // full again, so forgetting it changes nothing
				delete(l.buckets, k)
			}
		}
		l.swept = now
	}
	b := l.buckets[key]
	if b == nil {
		b = &bucket{Limiter: rate.NewLimiter(rate.Every(l.rate.Per/time.Duration(l.rate.Count)), l.rate.Count)}
		l.buckets[key] = b
	}
	b.used = now
	l.mu.Unlock()

	res := b.ReserveN(now, 1)
	wait := res.DelayFrom(now)
	if wait == 0 {
		return true
	}
	res.CancelAt(now)
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	WriteError(w, r, Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "You are going a little too fast. Wait a moment, then try again."})
	return false
}
