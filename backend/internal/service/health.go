package service

import (
	"errors"
	"sort"
	"sync"
	"time"

	"moneybloom/internal/market"
)

// ProviderHealth is shown in the UI status bar.
type ProviderHealth struct {
	Name       string    `json:"name"`
	OK         bool      `json:"ok"`
	LastOK     time.Time `json:"lastOk,omitzero"`
	LastError  string    `json:"lastError,omitempty"`
	LastErrAt  time.Time `json:"lastErrorAt,omitzero"`
	LatencyMs  int64     `json:"latencyMs"` // EWMA of successful calls
	Calls      int64     `json:"calls"`
	Errors     int64     `json:"errors"`
	CoolingOff bool      `json:"coolingOff"`
}

type healthBook struct {
	mu    sync.Mutex
	m     map[string]*ProviderHealth
	until map[string]time.Time // rate-limit backoff
	fails map[string]int       // consecutive rate-limits, for exponential backoff
}

func newHealthBook() *healthBook {
	return &healthBook{m: map[string]*ProviderHealth{}, until: map[string]time.Time{}, fails: map[string]int{}}
}

func (h *healthBook) register(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.m[name]; !ok {
		h.m[name] = &ProviderHealth{Name: name, OK: true}
	}
}

func (h *healthBook) record(name string, d time.Duration, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ph := h.m[name]
	if ph == nil {
		ph = &ProviderHealth{Name: name}
		h.m[name] = ph
	}
	ph.Calls++
	switch {
	case err == nil || errors.Is(err, market.ErrNotFound) || errors.Is(err, market.ErrUnsupported):
		ph.OK = true
		ph.LastOK = time.Now()
		ms := d.Milliseconds()
		if ph.LatencyMs == 0 {
			ph.LatencyMs = ms
		} else {
			ph.LatencyMs = (ph.LatencyMs*7 + ms) / 8
		}
		h.fails[name] = 0
	default:
		ph.OK = false
		ph.Errors++
		ph.LastError = err.Error()
		ph.LastErrAt = time.Now()
		if errors.Is(err, market.ErrRateLimited) {
			n := min(h.fails[name]+1, 6)
			h.fails[name] = n
			h.until[name] = time.Now().Add(time.Duration(1<<n) * 5 * time.Second) // 10s … 5m20s
		}
	}
}

func (h *healthBook) coolingDown(name string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return time.Now().Before(h.until[name])
}

func (h *healthBook) snapshot() []ProviderHealth {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]ProviderHealth, 0, len(h.m))
	now := time.Now()
	for _, ph := range h.m {
		c := *ph
		c.CoolingOff = now.Before(h.until[ph.Name])
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
