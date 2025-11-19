package gcplog

import (
	"crypto/sha256"
	"fmt"
	"sync"
	"time"

	"cloud.google.com/go/logging"
)

// cacheEntry represents a cached log query result
type cacheEntry struct {
	entries   []*logging.Entry
	timestamp time.Time
}

// Cache provides a simple in-memory cache for log entries
type Cache struct {
	mu      sync.RWMutex
	entries map[string]cacheEntry
	ttl     time.Duration
}

// NewCache creates a new cache with the specified TTL
func NewCache(ttl time.Duration) *Cache {
	c := &Cache{
		entries: make(map[string]cacheEntry),
		ttl:     ttl,
	}

	// Start cleanup goroutine
	go c.cleanup()

	return c
}

// Get retrieves cached entries if they exist and are not expired
func (c *Cache) Get(key string) ([]*logging.Entry, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, exists := c.entries[key]
	if !exists {
		return nil, false
	}

	// Check if entry is expired
	if time.Since(entry.timestamp) > c.ttl {
		return nil, false
	}

	return entry.entries, true
}

// Set stores entries in the cache
func (c *Cache) Set(key string, entries []*logging.Entry) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries[key] = cacheEntry{
		entries:   entries,
		timestamp: time.Now(),
	}
}

// cleanup periodically removes expired entries
func (c *Cache) cleanup() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		c.mu.Lock()
		now := time.Now()
		for key, entry := range c.entries {
			if now.Sub(entry.timestamp) > c.ttl {
				delete(c.entries, key)
			}
		}
		c.mu.Unlock()
	}
}

// generateCacheKey creates a unique key for a log query
func generateCacheKey(namespace, pod, container, startTime, completionTime string) string {
	data := fmt.Sprintf("%s:%s:%s:%s:%s", namespace, pod, container, startTime, completionTime)
	hash := sha256.Sum256([]byte(data))
	return fmt.Sprintf("%x", hash)
}
