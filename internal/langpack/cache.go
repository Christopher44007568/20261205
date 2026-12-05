package langpack

import (
	"sort"
	"sync"
	"time"
)

// CacheEntry is one verified module pack stored under its manifest version.
type CacheEntry struct {
	Lang     string      `json:"lang"`
	ModuleID string      `json:"moduleId"`
	Version  string      `json:"version"`
	Pack     *ModulePack `json:"pack"`
	SavedAt  time.Time   `json:"savedAt"`
}

func cacheKey(version, lang, moduleID string) string {
	return version + "\x00" + lang + "\x00" + moduleID
}

// VersionedCache namespaces every entry by manifest version. A version change
// makes old entries unreachable by key and InvalidateVersion evicts them.
type VersionedCache struct {
	mu      sync.Mutex
	entries map[string]*CacheEntry
	hits    int64
	misses  int64
}

// NewVersionedCache creates an empty cache.
func NewVersionedCache() *VersionedCache {
	return &VersionedCache{entries: make(map[string]*CacheEntry)}
}

// Get returns the entry for the exact (version, lang, module) tuple.
func (c *VersionedCache) Get(lang, moduleID, version string) (*CacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[cacheKey(version, lang, moduleID)]
	if ok {
		c.hits++
		return e, true
	}
	c.misses++
	return nil, false
}

// Set stores a verified pack.
func (c *VersionedCache) Set(lang, moduleID, version string, pack *ModulePack, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[cacheKey(version, lang, moduleID)] = &CacheEntry{
		Lang: lang, ModuleID: moduleID, Version: version, Pack: pack, SavedAt: now,
	}
}

// InvalidateVersion removes every entry belonging to version and returns count.
// Called when the cached manifest version is updated so old modules die.
func (c *VersionedCache) InvalidateVersion(version string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	prefix := version + "\x00"
	removed := 0
	for key := range c.entries {
		if len(key) > len(prefix) && key[:len(prefix)] == prefix {
			delete(c.entries, key)
			removed++
		}
	}
	return removed
}

// InvalidateAll clears the cache.
func (c *VersionedCache) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]*CacheEntry)
}

// Len returns the number of cached entries.
func (c *VersionedCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// Versions returns the distinct cached manifest versions sorted.
func (c *VersionedCache) Versions() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	seen := make(map[string]struct{})
	for _, e := range c.entries {
		seen[e.Version] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// Stats returns hit/miss counters and entry count.
func (c *VersionedCache) Stats() (hits, misses int64, entries int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits, c.misses, len(c.entries)
}
