package fetch

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Cache remembers results for a while. Several people asking for the same thing cause one request,
// and the work goes on even when the player that asked has already given up.
type Cache[T any] struct {
	mu    sync.Mutex
	items map[string]*entry[T]
	max   int
}

type entry[T any] struct {
	done    chan struct{}
	value   T
	err     error
	expires time.Time
}

func NewCache[T any](max int) *Cache[T] { return &Cache[T]{items: map[string]*entry[T]{}, max: max} }

func (c *Cache[T]) Get(ctx context.Context, key string, limit time.Duration, fn func(context.Context) (T, time.Duration, error)) (T, error) {
	c.mu.Lock()
	e := c.items[key]
	if e != nil {
		select {
		case <-e.done:
			if time.Now().After(e.expires) {
				e = nil
			}
		default:
		}
	}
	if e == nil {
		e = &entry[T]{done: make(chan struct{})}
		c.trim()
		c.items[key] = e
		go func() {
			work, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
			defer cancel()
			var ttl time.Duration
			defer func() {
				if r := recover(); r != nil {
					e.err, ttl = fmt.Errorf("internal error: %v", r), 0
				}
				e.expires = time.Now().Add(ttl)
				close(e.done)
			}()
			e.value, ttl, e.err = fn(work)
			if e.err != nil {
				ttl = 0
			}
		}()
	}
	c.mu.Unlock()
	select {
	case <-e.done:
		return e.value, e.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

// Set puts a result in, in the place of an older one.
func (c *Cache[T]) Set(key string, value T, ttl time.Duration) {
	e := &entry[T]{done: make(chan struct{}), value: value, expires: time.Now().Add(ttl)}
	close(e.done)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.trim()
	c.items[key] = e
}

// Known is a result that is already here. It never asks.
func (c *Cache[T]) Known(key string) (value T, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.items[key]; e != nil {
		select {
		case <-e.done:
			if e.err == nil && time.Now().Before(e.expires) {
				return e.value, true
			}
		default:
		}
	}
	return value, false
}

func (c *Cache[T]) trim() {
	if len(c.items) < c.max {
		return
	}
	now := time.Now()
	for k, e := range c.items {
		select {
		case <-e.done:
			if now.After(e.expires) || len(c.items) >= c.max {
				delete(c.items, k)
			}
		default:
		}
	}
}
