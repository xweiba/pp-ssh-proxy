package router

import (
	"sync"
	"time"
)

// DomainEntry records the best known route for a domain.
type DomainEntry struct {
	BestNode    string // "direct" | node ID
	BestName    string // display name
	Latency     time.Duration
	Throughput  float64 // Mbps
	Hits        int64
	LastTried   time.Time
	LastSuccess time.Time
	Failures    int // consecutive failures
}

// DomainCache is a thread-safe cache of domain → best route mappings.
// Max 5000 entries, LRU eviction when full.
type DomainCache struct {
	mu      sync.RWMutex
	entries map[string]*DomainEntry
	maxSize int
}

func NewDomainCache(maxSize int) *DomainCache {
	return &DomainCache{entries: make(map[string]*DomainEntry), maxSize: maxSize}
}

func (c *DomainCache) Get(domain string) *DomainEntry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.entries[domain]
}

func (c *DomainCache) Set(domain, node, name string, latency time.Duration, throughput float64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.entries) >= c.maxSize {
		// Evict oldest entry
		var oldest string
		var oldestTime time.Time
		for k, v := range c.entries {
			if oldest == "" || v.LastTried.Before(oldestTime) {
				oldest = k
				oldestTime = v.LastTried
			}
		}
		delete(c.entries, oldest)
	}

	e, ok := c.entries[domain]
	if !ok {
		e = &DomainEntry{}
		c.entries[domain] = e
	}
	e.BestNode = node
	e.BestName = name
	e.Latency = latency
	e.Throughput = throughput
	e.LastSuccess = time.Now()
	e.Failures = 0
}

func (c *DomainCache) RecordFailure(domain string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[domain]; ok {
		e.Failures++
		e.LastTried = time.Now()
		// If too many failures, evict to force re-probe
		if e.Failures >= 3 {
			delete(c.entries, domain)
		}
	}
}

func (c *DomainCache) RecordHit(domain string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[domain]; ok {
		e.Hits++
		e.LastTried = time.Now()
	}
}

func (c *DomainCache) Evict(domain string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, domain)
}

// EvictIf removes a domain entry only when it still points at the expected node.
func (c *DomainCache) EvictIf(domain, node string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[domain]
	if !ok || e.BestNode != node {
		return false
	}
	delete(c.entries, domain)
	return true
}

// Stats returns total entries and top entries by hits.
func (c *DomainCache) Stats() (total int, top []DomainEntry) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	total = len(c.entries)
	for _, e := range c.entries {
		top = append(top, *e)
	}
	// Sort by hits descending (simple bubble for small N)
	for i := 0; i < len(top); i++ {
		for j := i + 1; j < len(top); j++ {
			if top[j].Hits > top[i].Hits {
				top[i], top[j] = top[j], top[i]
			}
		}
	}
	if len(top) > 20 {
		top = top[:20]
	}
	return
}
