package httpapi

import (
	"sync"
	"time"
)

type ttlCacheEntry[T any] struct {
	value     T
	expiresAt time.Time
}

type ttlCache[T any] struct {
	mu      sync.Mutex
	entries map[string]ttlCacheEntry[T]
	limit   int
	ttl     time.Duration
}

func newTTLCache[T any](limit int, ttl time.Duration) *ttlCache[T] {
	if limit < 1 {
		limit = 1
	}
	return &ttlCache[T]{
		entries: make(map[string]ttlCacheEntry[T]),
		limit:   limit,
		ttl:     ttl,
	}
}

func (c *ttlCache[T]) get(key string) (T, bool) {
	var zero T
	if c == nil {
		return zero, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return zero, false
	}
	if !time.Now().Before(entry.expiresAt) {
		delete(c.entries, key)
		return zero, false
	}
	return entry.value, true
}

func (c *ttlCache[T]) set(key string, value T) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if len(c.entries) >= c.limit {
		for cacheKey, entry := range c.entries {
			if !now.Before(entry.expiresAt) {
				delete(c.entries, cacheKey)
			}
		}
	}
	if len(c.entries) >= c.limit {
		oldestKey := ""
		var oldestAt time.Time
		for cacheKey, entry := range c.entries {
			if oldestKey == "" || entry.expiresAt.Before(oldestAt) {
				oldestKey = cacheKey
				oldestAt = entry.expiresAt
			}
		}
		if oldestKey != "" {
			delete(c.entries, oldestKey)
		}
	}
	c.entries[key] = ttlCacheEntry[T]{
		value:     value,
		expiresAt: now.Add(c.ttl),
	}
}
