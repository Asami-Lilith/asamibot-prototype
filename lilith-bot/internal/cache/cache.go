// Package cache provides a small generics TTL+LRU cache and a singleflight
// helper for token fetches and other duplicate work.
package cache

import (
	"container/list"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

type entry[K comparable, V any] struct {
	key     K
	val     V
	expires time.Time
}

type Cache[K comparable, V any] struct {
	mu      sync.Mutex
	items   map[K]*list.Element
	lru     *list.List
	max     int
	ttl     time.Duration
	now     func() time.Time
	hits    uint64
	misses  uint64
	evicted uint64
	onEvict func(K, V)
}

func New[K comparable, V any](max int, ttl time.Duration) *Cache[K, V] {
	if max <= 0 {
		max = 1024
	}
	return &Cache[K, V]{items: make(map[K]*list.Element, max), lru: list.New(), max: max, ttl: ttl, now: time.Now}
}

// SetClock is for tests.
func (c *Cache[K, V]) SetClock(fn func() time.Time) { c.now = fn }

func (c *Cache[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if !ok {
		c.misses++
		var zero V
		return zero, false
	}
	ent := e.Value.(*entry[K, V])
	if c.ttl > 0 && c.now().After(ent.expires) {
		c.removeElement(e)
		c.misses++
		var zero V
		return zero, false
	}
	c.lru.MoveToFront(e)
	c.hits++
	return ent.val, true
}

func (c *Cache[K, V]) Set(key K, val V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	exp := time.Time{}
	if c.ttl > 0 {
		exp = c.now().Add(c.ttl)
	}
	if e, ok := c.items[key]; ok {
		ent := e.Value.(*entry[K, V])
		ent.val = val
		ent.expires = exp
		c.lru.MoveToFront(e)
		return
	}
	ent := &entry[K, V]{key: key, val: val, expires: exp}
	e := c.lru.PushFront(ent)
	c.items[key] = e
	for c.lru.Len() > c.max {
		last := c.lru.Back()
		if last == nil {
			break
		}
		c.removeElement(last)
		c.evicted++
	}
}

func (c *Cache[K, V]) removeElement(e *list.Element) {
	ent := e.Value.(*entry[K, V])
	delete(c.items, ent.key)
	c.lru.Remove(e)
	if c.onEvict != nil {
		c.onEvict(ent.key, ent.val)
	}
}

func (c *Cache[K, V]) Delete(key K) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.items[key]; ok {
		c.removeElement(e)
	}
}

func (c *Cache[K, V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lru.Len()
}

func (c *Cache[K, V]) Stats() (hits, misses, evicted uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits, c.misses, c.evicted
}

// PurgeExpired removes expired entries; called opportunistically.
func (c *Cache[K, V]) PurgeExpired() {
	if c.ttl <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for e := c.lru.Back(); e != nil; {
		prev := e.Prev()
		ent := e.Value.(*entry[K, V])
		if now.After(ent.expires) {
			c.removeElement(e)
		}
		e = prev
	}
}

// Group is an alias so callers depend on this package, not x/sync.
type Group = singleflight.Group
