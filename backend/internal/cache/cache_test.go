package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"moneybloom/internal/market"
)

func TestCoalescesConcurrentCalls(t *testing.T) {
	c := New()
	var calls atomic.Int32
	fn := func(ctx context.Context) (int, error) {
		calls.Add(1)
		time.Sleep(50 * time.Millisecond)
		return 42, nil
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := Get(context.Background(), c, "k", Policy{Fresh: time.Minute}, fn)
			if err != nil || v != 42 {
				t.Errorf("got %v %v", v, err)
			}
		}()
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("want 1 upstream call, got %d", n)
	}
}

func TestStaleWhileRevalidate(t *testing.T) {
	c := New()
	now := time.Now()
	c.now = func() time.Time { return now }
	var n atomic.Int32
	fn := func(ctx context.Context) (int32, error) { return n.Add(1), nil }
	p := Policy{Fresh: time.Second, Stale: time.Minute}

	v, _ := Get(context.Background(), c, "k", p, fn)
	if v != 1 {
		t.Fatalf("first = %d", v)
	}
	now = now.Add(5 * time.Second) // stale window
	v, _ = Get(context.Background(), c, "k", p, fn)
	if v != 1 {
		t.Fatalf("stale read should return old value instantly, got %d", v)
	}
	deadline := time.Now().Add(time.Second)
	for {
		if got, ok := Peek[int32](c, "k"); ok && got == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background refresh did not land")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestServesLastGoodOnError(t *testing.T) {
	c := New()
	now := time.Now()
	c.now = func() time.Time { return now }
	p := Policy{Fresh: time.Second}
	_, _ = Get(context.Background(), c, "k", p, func(context.Context) (string, error) { return "good", nil })
	now = now.Add(time.Hour)
	v, err := Get(context.Background(), c, "k", p, func(context.Context) (string, error) { return "", errors.New("upstream down") })
	if err != nil || v != "good" {
		t.Fatalf("want last good value, got %q %v", v, err)
	}
}

func TestNotFoundIsCachedBriefly(t *testing.T) {
	c := New()
	var calls atomic.Int32
	fn := func(context.Context) (int, error) { calls.Add(1); return 0, market.ErrNotFound }
	for range 3 {
		if _, err := Get(context.Background(), c, "k", Policy{Fresh: time.Minute}, fn); !errors.Is(err, market.ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("negative result should be cached, got %d calls", calls.Load())
	}
}
