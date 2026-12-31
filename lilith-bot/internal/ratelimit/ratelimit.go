// Package ratelimit implements a token bucket and a keyed limiter.
package ratelimit

import (
	"context"
	"sync"
	"time"
)

// Bucket is a classic token bucket, safe for concurrent use.
type Bucket struct {
	mu     sync.Mutex
	rate   float64 // tokens per second
	burst  float64
	tokens float64
	last   time.Time
	now    func() time.Time
}

func NewBucket(ratePerSecond, burst float64) *Bucket {
	if ratePerSecond <= 0 {
		ratePerSecond = 1
	}
	if burst < 1 {
		burst = 1
	}
	return &Bucket{rate: ratePerSecond, burst: burst, tokens: burst, last: time.Now(), now: time.Now}
}

func (b *Bucket) SetClock(fn func() time.Time) {
	b.mu.Lock()
	b.now = fn
	b.last = fn()
	b.mu.Unlock()
}

// Reserve returns how long to wait before a token is available and takes it.
func (b *Bucket) Reserve() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * b.rate
		if b.tokens > b.burst {
			b.tokens = b.burst
		}
		b.last = now
	}
	if b.tokens >= 1 {
		b.tokens--
		return 0
	}
	need := (1 - b.tokens) / b.rate
	b.tokens = 0
	b.last = now.Add(time.Duration(need * float64(time.Second)))
	return time.Duration(need * float64(time.Second))
}

func (b *Bucket) Wait(ctx context.Context) error {
	for {
		d := b.Reserve()
		if d <= 0 {
			return nil
		}
		t := time.NewTimer(d)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
}

// Keyed keeps a bucket per key and garbage-collects idle buckets.
type Keyed struct {
	mu      sync.Mutex
	buckets map[string]*bucketEntry
	rate    float64
	burst   float64
	idle    time.Duration
	now     func() time.Time
}

type bucketEntry struct {
	b        *Bucket
	lastUsed time.Time
}

func NewKeyed(ratePerSecond, burst float64, idle time.Duration) *Keyed {
	if idle <= 0 {
		idle = 30 * time.Minute
	}
	return &Keyed{buckets: map[string]*bucketEntry{}, rate: ratePerSecond, burst: burst, idle: idle, now: time.Now}
}

func (k *Keyed) get(key string) *Bucket {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	if len(k.buckets) > 1024 {
		for id, e := range k.buckets {
			if now.Sub(e.lastUsed) > k.idle {
				delete(k.buckets, id)
			}
		}
	}
	e := k.buckets[key]
	if e == nil {
		e = &bucketEntry{b: NewBucket(k.rate, k.burst)}
		k.buckets[key] = e
	}
	e.lastUsed = now
	return e.b
}

func (k *Keyed) Wait(ctx context.Context, key string) error {
	return k.get(key).Wait(ctx)
}

// Parallel limits simultaneous work with a buffered channel.
type Parallel struct{ ch chan struct{} }

func NewParallel(n int) *Parallel {
	if n <= 0 {
		n = 1
	}
	return &Parallel{ch: make(chan struct{}, n)}
}

func (p *Parallel) Acquire(ctx context.Context) error {
	select {
	case p.ch <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Parallel) Release() { <-p.ch }
