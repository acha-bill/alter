// Package ops is for whoever runs Alter: metrics in the logs, a health summary, and
// the parts of backup and restore that need the product's own rules. Nothing here
// prints a name, address, message, memory, token or key.
package ops

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
)

// Interval is how often a process writes its summaries.
const Interval = time.Minute

// The log lines a Meter counts, written by httpx and llm.
const (
	requestLine = "request"
	modelLine   = "llm call"
)

// Meter counts what passes through the log and writes one "metrics" line per interval.
// The lines it reads carry no content, so neither does the summary. LOG_LEVEL must be
// info or debug: at warn there is nothing to count.
type Meter struct {
	next   slog.Handler
	totals *totals // shared by every logger derived from this one
}

// NewMeter wraps the handler every log line of a process goes through.
func NewMeter(next slog.Handler) *Meter { return &Meter{next: next, totals: &totals{}} }

func (m *Meter) Enabled(ctx context.Context, l slog.Level) bool { return m.next.Enabled(ctx, l) }

func (m *Meter) Handle(ctx context.Context, r slog.Record) error {
	switch r.Message {
	case requestLine:
		m.totals.request(r)
	case modelLine:
		m.totals.model(r)
	}
	return m.next.Handle(ctx, r)
}

func (m *Meter) WithAttrs(a []slog.Attr) slog.Handler {
	return &Meter{next: m.next.WithAttrs(a), totals: m.totals}
}

func (m *Meter) WithGroup(name string) slog.Handler {
	return &Meter{next: m.next.WithGroup(name), totals: m.totals}
}

// Run writes a summary every interval until ctx ends, and one last time then. A quiet
// interval writes nothing.
func (m *Meter) Run(ctx context.Context, log *slog.Logger, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			m.Flush(log)
			return
		case <-tick.C:
			m.Flush(log)
		}
	}
}

// Flush writes the summary and starts counting again.
func (m *Meter) Flush(log *slog.Logger) {
	t := m.totals.take()
	if t.requests > 0 {
		attrs := []any{"requests", t.requests, "errors_5xx", t.failed, "refused_4xx", t.refused, "rate_limited", t.limited,
			"p50_ms", percentile(t.took, 50), "p95_ms", percentile(t.took, 95)}
		if route, n := most(t.failing); n > 0 {
			attrs = append(attrs, "most_errors", route)
		}
		log.Info("metrics", append([]any{"kind", "http"}, attrs...)...)
	}
	if t.calls > 0 {
		var why []any
		for _, k := range sorted(t.fallbacks) {
			why = append(why, slog.Int(k, t.fallbacks[k]))
		}
		n := 0
		for _, c := range t.fallbacks {
			n += c
		}
		log.Info("metrics", "kind", "llm", "calls", t.calls, "fallbacks", n, "cost_micros", t.cost, slog.Group("fallback_reasons", why...))
	}
}

// maxSamples bounds memory. Beyond it, percentiles describe the first requests only.
const maxSamples = 10_000

type counts struct {
	requests, failed, refused, limited int
	took                               []int64 // milliseconds
	failing                            map[string]int

	calls, cost int64
	fallbacks   map[string]int
}

type totals struct {
	mu sync.Mutex
	c  counts
}

func (t *totals) take() counts {
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.c
	t.c = counts{}
	return c
}

func (t *totals) request(r slog.Record) {
	var status, ms int64
	var route string
	var gone bool
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "status":
			status = number(a.Value)
		case "ms":
			ms = number(a.Value)
		case "route":
			route = a.Value.String()
		case "client_gone":
			gone = true
		}
		return true
	})
	if route == "GET /healthz" || route == "GET /readyz" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	c := &t.c
	c.requests++
	switch {
	case gone:
	case status >= 500:
		c.failed++
		if c.failing == nil {
			c.failing = map[string]int{}
		}
		c.failing[route]++
	case status == 429:
		c.limited++
	case status >= 400:
		c.refused++
	}
	// A realtime request lasts as long as the connection.
	if route != "GET /v1/realtime" && len(c.took) < maxSamples {
		c.took = append(c.took, ms)
	}
}

func (t *totals) model(r slog.Record) {
	var outcome string
	var cost int64
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "outcome":
			outcome = a.Value.String()
		case "cost_micros":
			cost = number(a.Value)
		}
		return true
	})
	t.mu.Lock()
	defer t.mu.Unlock()
	c := &t.c
	c.cost += cost
	// "invalid" is a second line about a call that was already counted.
	if outcome != "invalid" {
		c.calls++
	}
	if outcome != "ok" && outcome != "canceled" {
		if c.fallbacks == nil {
			c.fallbacks = map[string]int{}
		}
		c.fallbacks[outcome]++
	}
}

func number(v slog.Value) int64 {
	if v = v.Resolve(); v.Kind() == slog.KindInt64 {
		return v.Int64()
	}
	return 0
}

// percentile sorts v and returns the value that p percent do not exceed.
func percentile(v []int64, p int) int64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return v[(len(v)*p+99)/100-1]
}

func sorted(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func most(m map[string]int) (name string, n int) {
	for _, k := range sorted(m) {
		if m[k] > n {
			name, n = k, m[k]
		}
	}
	return strings.TrimSpace(name), n
}
