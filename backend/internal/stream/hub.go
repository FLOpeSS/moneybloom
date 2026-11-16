// Package stream pushes live quotes to browsers over Server-Sent Events.
//
// One poller serves every client: it polls the union of all subscribed
// symbols in a single batched upstream call per tick and fans out only the
// quotes that changed. N open tabs cost the same upstream traffic as one.
package stream

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"moneybloom/internal/market"
)

type Fetcher interface {
	FetchQuotes(ctx context.Context, symbols []string) ([]market.Quote, error)
}

type Hub struct {
	f        Fetcher
	interval time.Duration

	mu     sync.Mutex
	subs   map[*Sub]struct{}
	refcnt map[string]int
	last   map[string]market.Quote
	wake   chan struct{}
}

// Sub is one connected client.
type Sub struct {
	C       chan []market.Quote // buffered; slow clients drop intermediate ticks
	symbols map[string]bool
}

func New(f Fetcher, interval time.Duration) *Hub {
	return &Hub{
		f: f, interval: interval,
		subs: map[*Sub]struct{}{}, refcnt: map[string]int{}, last: map[string]market.Quote{},
		wake: make(chan struct{}, 1),
	}
}

// Subscribe registers a client. It immediately receives the last known
// quotes for its symbols, then deltas.
func (h *Hub) Subscribe(symbols []string) *Sub {
	s := &Sub{C: make(chan []market.Quote, 4), symbols: map[string]bool{}}
	h.mu.Lock()
	var snapshot []market.Quote
	added := false
	for _, sym := range symbols {
		if s.symbols[sym] {
			continue
		}
		s.symbols[sym] = true
		if h.refcnt[sym] == 0 {
			added = true
		}
		h.refcnt[sym]++
		if q, ok := h.last[sym]; ok {
			snapshot = append(snapshot, q)
		}
	}
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	if len(snapshot) > 0 {
		s.C <- snapshot
	}
	if added {
		h.poke()
	}
	return s
}

func (h *Hub) Unsubscribe(s *Sub) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[s]; !ok {
		return
	}
	delete(h.subs, s)
	for sym := range s.symbols {
		if h.refcnt[sym]--; h.refcnt[sym] <= 0 {
			delete(h.refcnt, sym)
			delete(h.last, sym)
		}
	}
}

func (h *Hub) poke() {
	select {
	case h.wake <- struct{}{}:
	default:
	}
}

// Run polls until ctx is cancelled.
func (h *Hub) Run(ctx context.Context) {
	t := time.NewTicker(h.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-h.wake:
		}
		h.tick(ctx)
	}
}

func (h *Hub) tick(ctx context.Context) {
	h.mu.Lock()
	syms := slices.Sorted(maps.Keys(h.refcnt))
	h.mu.Unlock()
	if len(syms) == 0 {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	qs, err := h.f.FetchQuotes(cctx, syms)
	cancel()
	if err != nil {
		slog.Debug("stream poll failed", "err", err)
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	var changed []market.Quote
	for _, q := range qs {
		if _, live := h.refcnt[q.Symbol]; !live {
			continue
		}
		prev, ok := h.last[q.Symbol]
		if ok && prev.Price == q.Price && prev.Volume == q.Volume && prev.Bid == q.Bid && prev.Ask == q.Ask {
			continue
		}
		h.last[q.Symbol] = q
		changed = append(changed, q)
	}
	if len(changed) == 0 {
		return
	}
	for s := range h.subs {
		var mine []market.Quote
		for _, q := range changed {
			if s.symbols[q.Symbol] {
				mine = append(mine, q)
			}
		}
		if len(mine) == 0 {
			continue
		}
		select {
		case s.C <- mine:
		default: // client is slow; it will catch up on the next tick
		}
	}
}
