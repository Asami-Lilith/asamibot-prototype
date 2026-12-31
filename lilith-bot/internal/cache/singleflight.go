package cache

import (
	"context"
	"sync"
)

// DoContext is like singleflight.Group.Do but cancels waiters when their own
// context ends and does not cancel the shared fn for other waiters.
func DoContext[T any](g *Group, key string, ctx context.Context, fn func() (T, error)) (T, error) {
	var zero T
	ch := g.DoChan(key, func() (any, error) { return fn() })
	select {
	case res := <-ch:
		if res.Err != nil {
			return zero, res.Err
		}
		return res.Val.(T), nil
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// Once is a tiny memo for per-key initialisation.
type Once struct {
	mu sync.Mutex
	m  map[string]*onceEntry
}

type onceEntry struct {
	done chan struct{}
	val  any
	err  error
}

func (o *Once) Do(key string, fn func() (any, error)) (any, error) {
	o.mu.Lock()
	if o.m == nil {
		o.m = map[string]*onceEntry{}
	}
	if e, ok := o.m[key]; ok {
		o.mu.Unlock()
		<-e.done
		return e.val, e.err
	}
	e := &onceEntry{done: make(chan struct{})}
	o.m[key] = e
	o.mu.Unlock()
	e.val, e.err = fn()
	close(e.done)
	return e.val, e.err
}
